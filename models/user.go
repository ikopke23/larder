package models

import "time"

type User struct {
	UID          string    `json:"uid"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	PasswordSalt string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

type UserPublic struct {
	UID      string `json:"uid"`
	Username string `json:"username"`
}
