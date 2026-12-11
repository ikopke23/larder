package users

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	sqlCreateUser = `
        INSERT INTO users (username, email, password_hash, password_salt)
        VALUES ($1, $2, $3, $4)
        RETURNING uid, username, email, created_at`

	sqlCreateSystemUser = `
        INSERT INTO users (username, email, password_hash, password_salt, is_system)
        VALUES ($1, $2, $3, $4, TRUE)
        RETURNING uid, username, email, is_admin, is_system, created_at`

	sqlMarkUserSystem = `UPDATE users SET is_system = TRUE WHERE uid = $1 AND NOT is_system`

	sqlGetUserByUsername = `
        SELECT uid, username, email, password_hash, password_salt, created_at
        FROM users WHERE LOWER(username) = LOWER($1)`

	sqlGetUserByUID = `
        SELECT uid, username, email, is_admin, is_system, created_at FROM users WHERE uid = $1`

	sqlGetUsernameByUID = `SELECT username FROM users WHERE uid = $1`

	sqlUpdateUsername = `UPDATE users SET username = $2 WHERE uid = $1 RETURNING uid, username, is_admin, is_system, created_at`

	sqlGetUserByEmail = `
        SELECT uid, username, email, password_hash, password_salt, created_at
        FROM users WHERE LOWER(email) = LOWER($1)`

	sqlCreateResetToken = `
        INSERT INTO password_reset_token (token, uid, expires_at)
        VALUES ($1, $2, $3)`

	sqlGetResetToken = `
        SELECT token, uid, expires_at, used, created_at
        FROM password_reset_token WHERE token = $1`

	sqlCountActiveResetTokens = `
        SELECT COUNT(*) FROM password_reset_token prt
        JOIN users u ON u.uid = prt.uid
        WHERE LOWER(u.email) = LOWER($1)
          AND prt.used = FALSE
          AND prt.expires_at > NOW()
          AND prt.created_at > NOW() - INTERVAL '1 hour'`

	sqlMarkTokenUsed = `
        UPDATE password_reset_token SET used = TRUE WHERE token = $1`

	sqlInvalidateUserTokens = `
        UPDATE password_reset_token SET used = TRUE
        WHERE uid = $1 AND used = FALSE`

	sqlUpdatePassword = `
        UPDATE users SET password_hash = $2, password_salt = $3 WHERE uid = $1`

	sqlDeleteExpiredResetTokens = `
        DELETE FROM password_reset_token WHERE expires_at < NOW()`

	sqlGetAdminFlagsByUsername = `
        SELECT uid, is_admin, is_system FROM users WHERE LOWER(username) = LOWER($1)`

	sqlLockAdmins = `SELECT uid FROM users WHERE is_admin FOR UPDATE`

	sqlSetAdmin = `UPDATE users SET is_admin = $2 WHERE uid = $1`

	sqlIsAdmin = `SELECT is_admin FROM users WHERE uid = $1`

	sqlGetPublicProfile = `
        SELECT uid, username, created_at, is_system FROM users WHERE uid = $1`

	// $2 = publicOnly: count only recipes shared with a system (Public) family.
	sqlCountUserRecipes = `
        SELECT COUNT(*) FROM recipe r
        WHERE r.author_uid = $1
          AND (NOT $2::boolean OR EXISTS(
              SELECT 1 FROM recipe_family rf JOIN family f ON f.fid = rf.fid
              WHERE rf.rid = r.rid AND f.is_system))`

	sqlUserAvgRating = `
        SELECT AVG(rating) FROM recipe_user WHERE uid = $1 AND rating IS NOT NULL`

	sqlUserTotalTimesCooked = `
        SELECT COALESCE(SUM(times_cooked), 0) FROM recipe_user WHERE uid = $1`

	// $2 = publicOnly: choose the favorite only among public recipes.
	sqlUserFavoriteRecipe = `
        SELECT r.rid, r.name, ru.times_cooked
        FROM recipe_user ru
        JOIN recipe r ON r.rid = ru.rid
        WHERE ru.uid = $1 AND ru.times_cooked > 0
          AND (NOT $2::boolean OR EXISTS(
              SELECT 1 FROM recipe_family rf JOIN family f ON f.fid = rf.fid
              WHERE rf.rid = r.rid AND f.is_system))
        ORDER BY ru.times_cooked DESC, r.rid
        LIMIT 1`

	// $2 = publicOnly: count only ratings on public recipes.
	sqlUserMostReviewedAuthor = `
        SELECT u.uid, u.username
        FROM recipe_user ru
        JOIN recipe r ON r.rid = ru.rid
        JOIN users u ON u.uid = r.author_uid
        WHERE ru.uid = $1 AND ru.rating IS NOT NULL
          AND (NOT $2::boolean OR EXISTS(
              SELECT 1 FROM recipe_family rf JOIN family f ON f.fid = rf.fid
              WHERE rf.rid = r.rid AND f.is_system))
        GROUP BY u.uid, u.username
        ORDER BY COUNT(*) DESC, u.username
        LIMIT 1`

	sqlListAdmins = `
        SELECT uid, username, created_at FROM users WHERE is_admin ORDER BY username`
)

var (
	// ErrUserNotFound is returned when no user matches the given username.
	ErrUserNotFound = errors.New("user not found")
	// ErrSystemUser is returned when trying to grant admin to a system account.
	ErrSystemUser = errors.New("system accounts cannot be admins")
	// ErrLastAdmin is returned when revoking admin would leave no admins.
	ErrLastAdmin = errors.New("cannot revoke the last admin")
)

func CreateUser(conn *pgxpool.Pool, username, email, passwordHash, passwordSalt string) (*models.User, error) {
	user := &models.User{}
	err := conn.QueryRow(context.Background(), sqlCreateUser,
		strings.ToLower(username), email, passwordHash, passwordSalt,
	).Scan(&user.UID, &user.Username, &user.Email, &user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

// GetOrCreateSystemUser returns the user with the given username, creating it
// if absent. It is meant for non-human import accounts (e.g. the TheMealDB
// bot): the account is seeded with a random, unrecoverable password so it can
// own recipes but can never be logged into. The account is marked is_system,
// including an existing account that predates the flag.
func GetOrCreateSystemUser(conn *pgxpool.Pool, username, email string) (*models.User, error) {
	u, err := GetUserByUsername(conn, username)
	if err == nil {
		if !strings.EqualFold(u.Email, email) {
			return nil, fmt.Errorf("system user %q exists but belongs to another account (email %q)", username, u.Email)
		}
		if _, err := conn.Exec(context.Background(), sqlMarkUserSystem, u.UID); err != nil {
			return nil, fmt.Errorf("mark system user: %w", err)
		}
		u.IsSystem = true
		return u, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return nil, fmt.Errorf("generate system user secret: %w", err)
	}
	secret := hex.EncodeToString(buf[:])
	user := &models.User{}
	err = conn.QueryRow(context.Background(), sqlCreateSystemUser,
		strings.ToLower(username), email, secret, secret,
	).Scan(&user.UID, &user.Username, &user.Email, &user.IsAdmin, &user.IsSystem, &user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create system user: %w", err)
	}
	return user, nil
}

func GetUserByUsername(conn *pgxpool.Pool, username string) (*models.User, error) {
	user := &models.User{}
	err := conn.QueryRow(context.Background(), sqlGetUserByUsername,
		username,
	).Scan(&user.UID, &user.Username, &user.Email, &user.PasswordHash, &user.PasswordSalt, &user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get user by username: %w", err)
	}
	return user, nil
}

func GetUsernameByUID(conn *pgxpool.Pool, uid string) (string, error) {
	var username string
	err := conn.QueryRow(context.Background(), sqlGetUsernameByUID, uid).Scan(&username)
	if err != nil {
		return "", fmt.Errorf("get username by uid: %w", err)
	}
	return username, nil
}

func GetUserByUID(conn *pgxpool.Pool, uid string) (*models.User, error) {
	user := &models.User{}
	err := conn.QueryRow(context.Background(), sqlGetUserByUID,
		uid,
	).Scan(&user.UID, &user.Username, &user.Email, &user.IsAdmin, &user.IsSystem, &user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get user by uid: %w", err)
	}
	return user, nil
}

func UpdateUsername(conn *pgxpool.Pool, uid, username string) (*models.User, error) {
	user := &models.User{}
	err := conn.QueryRow(context.Background(), sqlUpdateUsername, uid, strings.ToLower(username)).
		Scan(&user.UID, &user.Username, &user.IsAdmin, &user.IsSystem, &user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("update username: %w", err)
	}
	return user, nil
}

func GetUserComments(conn *pgxpool.Pool, uid string) ([]models.CommentWithRecipe, error) {
	rows, err := conn.Query(context.Background(),
		`SELECT c.cid, c.recipe_uid, r.name, c.author_uid, c.body, c.hidden, c.created_at
		 FROM comment c
		 JOIN recipe r ON r.rid = c.recipe_uid
		 WHERE c.author_uid = $1 AND c.hidden = FALSE
		 ORDER BY c.created_at DESC
		 LIMIT 50`,
		uid,
	)
	if err != nil {
		return nil, fmt.Errorf("get user comments: %w", err)
	}
	defer rows.Close()

	var comments []models.CommentWithRecipe
	for rows.Next() {
		var c models.CommentWithRecipe
		if err := rows.Scan(&c.CID, &c.RecipeUID, &c.RecipeName, &c.AuthorUID, &c.Body, &c.Hidden, &c.CreatedAt); err != nil {
			return nil, err
		}
		comments = append(comments, c)
	}
	return comments, nil
}

// GetPublicProfile returns the public fields of the user with the given uid,
// or ErrUserNotFound if there is none.
func GetPublicProfile(conn *pgxpool.Pool, uid string) (*models.UserProfilePublic, error) {
	p := &models.UserProfilePublic{}
	err := conn.QueryRow(context.Background(), sqlGetPublicProfile, uid).
		Scan(&p.UID, &p.Username, &p.CreatedAt, &p.IsSystem)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get public profile: %w", err)
	}
	return p, nil
}

// GetUserStats summarizes a user's recipes and activity. With publicOnly,
// total_recipes counts only the user's public recipes, the favorite recipe is
// chosen only among public recipes, and the most-reviewed author counts only
// ratings on public recipes (so it cannot reveal who the user shares a private
// family with), making the stats safe to show to anyone. avg_rating and
// total_times_cooked are aggregates of the user's own activity and are not
// filtered.
func GetUserStats(conn *pgxpool.Pool, uid string, publicOnly bool) (*models.UserStats, error) {
	stats := &models.UserStats{}

	if err := conn.QueryRow(context.Background(), sqlCountUserRecipes, uid, publicOnly).
		Scan(&stats.TotalRecipes); err != nil {
		return nil, fmt.Errorf("count recipes: %w", err)
	}

	conn.QueryRow(context.Background(), sqlUserAvgRating, uid).Scan(&stats.AvgRating)

	conn.QueryRow(context.Background(), sqlUserTotalTimesCooked, uid).Scan(&stats.TotalTimesCoooked)

	err := conn.QueryRow(context.Background(), sqlUserFavoriteRecipe, uid, publicOnly).
		Scan(&stats.FavoriteRecipeRID, &stats.FavoriteRecipeName, &stats.FavoriteRecipeTimesCoooked)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("get favorite recipe: %w", err)
	}

	err = conn.QueryRow(context.Background(), sqlUserMostReviewedAuthor, uid, publicOnly).
		Scan(&stats.MostReviewedAuthorUID, &stats.MostReviewedAuthorUsername)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("get most reviewed author: %w", err)
	}

	return stats, nil
}

func GetUserByEmail(conn *pgxpool.Pool, email string) (*models.User, error) {
	user := &models.User{}
	err := conn.QueryRow(context.Background(), sqlGetUserByEmail, email).
		Scan(&user.UID, &user.Username, &user.Email, &user.PasswordHash, &user.PasswordSalt, &user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get user by email: %w", err)
	}
	return user, nil
}

func CreateResetToken(conn *pgxpool.Pool, uid, token string, expiresAt time.Time) error {
	_, err := conn.Exec(context.Background(), sqlCreateResetToken, token, uid, expiresAt)
	if err != nil {
		return fmt.Errorf("create reset token: %w", err)
	}
	return nil
}

func GetResetToken(conn *pgxpool.Pool, token string) (*models.ResetToken, error) {
	t := &models.ResetToken{}
	err := conn.QueryRow(context.Background(), sqlGetResetToken, token).
		Scan(&t.Token, &t.UID, &t.ExpiresAt, &t.Used, &t.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get reset token: %w", err)
	}
	return t, nil
}

func CountActiveResetTokens(conn *pgxpool.Pool, email string) (int, error) {
	var count int
	err := conn.QueryRow(context.Background(), sqlCountActiveResetTokens, email).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count active reset tokens: %w", err)
	}
	return count, nil
}

// ConsumeResetToken atomically marks the token used, invalidates all sibling tokens
// for the same user, and updates the user's password hash and salt.
func ConsumeResetToken(conn *pgxpool.Pool, token, uid, newHash, newSalt string) error {
	tx, err := conn.Begin(context.Background())
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(context.Background())

	if _, err := tx.Exec(context.Background(), sqlMarkTokenUsed, token); err != nil {
		return fmt.Errorf("mark token used: %w", err)
	}
	if _, err := tx.Exec(context.Background(), sqlInvalidateUserTokens, uid); err != nil {
		return fmt.Errorf("invalidate user tokens: %w", err)
	}
	if _, err := tx.Exec(context.Background(), sqlUpdatePassword, uid, newHash, newSalt); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	return tx.Commit(context.Background())
}

func DeleteExpiredResetTokens(conn *pgxpool.Pool) error {
	_, err := conn.Exec(context.Background(), sqlDeleteExpiredResetTokens)
	if err != nil {
		return fmt.Errorf("delete expired reset tokens: %w", err)
	}
	return nil
}

// SetAdmin sets the is_admin flag for the user with the given username
// (case-insensitive) in its own transaction. changed is false when the flag
// already had the requested value. It returns ErrUserNotFound, ErrSystemUser
// (granting to a system account) or ErrLastAdmin (revoking the only admin).
func SetAdmin(conn *pgxpool.Pool, username string, admin bool) (bool, error) {
	ctx := context.Background()
	tx, err := conn.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	changed, err := SetAdminTx(tx, username, admin)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit set admin: %w", err)
	}
	return changed, nil
}

// SetAdminTx is SetAdmin inside a caller-owned transaction. The caller is
// responsible for committing or rolling back tx.
func SetAdminTx(tx pgx.Tx, username string, admin bool) (bool, error) {
	ctx := context.Background()
	var uid string
	var isAdmin, isSystem bool
	err := tx.QueryRow(ctx, sqlGetAdminFlagsByUsername, username).Scan(&uid, &isAdmin, &isSystem)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrUserNotFound
	}
	if err != nil {
		return false, fmt.Errorf("get user admin flags: %w", err)
	}

	if admin && isSystem {
		return false, ErrSystemUser
	}
	if isAdmin == admin {
		return false, nil
	}
	if !admin {
		// Lock every admin row so concurrent revokes serialize on the count.
		count, err := countLockedAdmins(tx)
		if err != nil {
			return false, err
		}
		if count <= 1 {
			return false, ErrLastAdmin
		}
	}

	if _, err := tx.Exec(ctx, sqlSetAdmin, uid, admin); err != nil {
		return false, fmt.Errorf("set admin: %w", err)
	}
	return true, nil
}

func countLockedAdmins(tx pgx.Tx) (int, error) {
	rows, err := tx.Query(context.Background(), sqlLockAdmins)
	if err != nil {
		return 0, fmt.Errorf("lock admins: %w", err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("lock admins: %w", err)
	}
	return count, nil
}

// ListAdmins returns uid, username and created_at of every admin, ordered by
// username.
func ListAdmins(conn *pgxpool.Pool) ([]models.User, error) {
	rows, err := conn.Query(context.Background(), sqlListAdmins)
	if err != nil {
		return nil, fmt.Errorf("list admins: %w", err)
	}
	defer rows.Close()

	var admins []models.User
	for rows.Next() {
		var u models.User
		if err := rows.Scan(&u.UID, &u.Username, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan admin: %w", err)
		}
		u.IsAdmin = true
		admins = append(admins, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list admins: %w", err)
	}
	return admins, nil
}

// IsAdmin reports whether the user with the given uid is a site admin. A uid
// that matches no user is not an admin (false, nil).
func IsAdmin(conn *pgxpool.Pool, uid string) (bool, error) {
	var isAdmin bool
	err := conn.QueryRow(context.Background(), sqlIsAdmin, uid).Scan(&isAdmin)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("is admin: %w", err)
	}
	return isAdmin, nil
}
