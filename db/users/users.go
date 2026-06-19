package users

import (
	"context"
	"fmt"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	sqlCreateUser = `
        INSERT INTO users (username, email, password_hash, password_salt)
        VALUES ($1, $2, $3, $4)
        RETURNING uid, username, email, created_at`

	sqlGetUserByUsername = `
        SELECT uid, username, email, password_hash, password_salt, created_at
        FROM users WHERE username = $1`

	sqlGetUserByUID = `
        SELECT uid, username, email, created_at FROM users WHERE uid = $1`

	sqlGetUsernameByUID = `SELECT username FROM users WHERE uid = $1`

	sqlUpdateUsername = `UPDATE users SET username = $2 WHERE uid = $1 RETURNING uid, username, created_at`
)

func CreateUser(conn *pgxpool.Pool, username, email, passwordHash, passwordSalt string) (*models.User, error) {
	user := &models.User{}
	err := conn.QueryRow(context.Background(), sqlCreateUser,
		username, email, passwordHash, passwordSalt,
	).Scan(&user.UID, &user.Username, &user.Email, &user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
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
	).Scan(&user.UID, &user.Username, &user.Email, &user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get user by uid: %w", err)
	}
	return user, nil
}

func UpdateUsername(conn *pgxpool.Pool, uid, username string) (*models.User, error) {
	user := &models.User{}
	err := conn.QueryRow(context.Background(), sqlUpdateUsername, uid, username).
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
