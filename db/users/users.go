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

	sqlUpdateUsername = `UPDATE users SET username = $2 WHERE uid = $1 RETURNING uid, username, created_at`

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
		Scan(&user.UID, &user.Username, &user.CreatedAt)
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

func GetUserStats(conn *pgxpool.Pool, uid string) (*models.UserStats, error) {
	stats := &models.UserStats{}

	if err := conn.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM recipe WHERE author_uid = $1`, uid,
	).Scan(&stats.TotalRecipes); err != nil {
		return nil, fmt.Errorf("count recipes: %w", err)
	}

	conn.QueryRow(context.Background(),
		`SELECT AVG(rating) FROM recipe_user WHERE uid = $1 AND rating IS NOT NULL`, uid,
	).Scan(&stats.AvgRating)

	conn.QueryRow(context.Background(),
		`SELECT COALESCE(SUM(times_cooked), 0) FROM recipe_user WHERE uid = $1`, uid,
	).Scan(&stats.TotalTimesCoooked)

	conn.QueryRow(context.Background(),
		`SELECT r.rid, r.name, ru.times_cooked
		 FROM recipe_user ru
		 JOIN recipe r ON r.rid = ru.rid
		 WHERE ru.uid = $1 AND ru.times_cooked > 0
		 ORDER BY ru.times_cooked DESC
		 LIMIT 1`,
		uid,
	).Scan(&stats.FavoriteRecipeRID, &stats.FavoriteRecipeName, &stats.FavoriteRecipeTimesCoooked)

	conn.QueryRow(context.Background(),
		`SELECT u.uid, u.username, COUNT(*) as cnt
		 FROM recipe_user ru
		 JOIN recipe r ON r.rid = ru.rid
		 JOIN users u ON u.uid = r.author_uid
		 WHERE ru.uid = $1 AND ru.rating IS NOT NULL
		 GROUP BY u.uid, u.username
		 ORDER BY cnt DESC
		 LIMIT 1`,
		uid,
	).Scan(&stats.MostReviewedAuthorUID, &stats.MostReviewedAuthorUsername)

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
