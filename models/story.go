package models

import "time"

type Story struct {
	SID           string    `json:"sid"`
	AuthorUID     *string   `json:"author_uid"`
	AuthorName    string    `json:"author_name"`
	Name          string    `json:"name"`
	Body          string    `json:"body"`
	IsPlaceholder bool      `json:"is_placeholder"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}
