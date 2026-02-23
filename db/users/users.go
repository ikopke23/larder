package users

import (
	"context"
	"fmt"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

func CreateUser(conn *pgxpool.Pool, username, email, passwordHash, passwordSalt string) (*models.User, error) {
	user := &models.User{}
	err := conn.QueryRow(context.Background(),
		`INSERT INTO users (username, email, password_hash, password_salt)
		 VALUES ($1, $2, $3, $4)
		 RETURNING uid, username, email, created_at`,
		username, email, passwordHash, passwordSalt,
	).Scan(&user.UID, &user.Username, &user.Email, &user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

func GetUserByUsername(conn *pgxpool.Pool, username string) (*models.User, error) {
	user := &models.User{}
	err := conn.QueryRow(context.Background(),
		`SELECT uid, username, email, password_hash, password_salt, created_at
		 FROM users WHERE username = $1`,
		username,
	).Scan(&user.UID, &user.Username, &user.Email, &user.PasswordHash, &user.PasswordSalt, &user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get user by username: %w", err)
	}
	return user, nil
}

func GetUserByUID(conn *pgxpool.Pool, uid string) (*models.User, error) {
	user := &models.User{}
	err := conn.QueryRow(context.Background(),
		`SELECT uid, username, email, created_at FROM users WHERE uid = $1`,
		uid,
	).Scan(&user.UID, &user.Username, &user.Email, &user.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get user by uid: %w", err)
	}
	return user, nil
}
