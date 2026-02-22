package models

import "time"

type Story struct {
	SID       string    `json:"sid"`
	AuthorUID string    `json:"author_uid"`
	Name      string    `json:"name"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}
