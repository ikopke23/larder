package models

import "time"

type Story struct {
	SID        string    `json:"sid"`
	AuthorName string    `json:"author_name"`
	Name       string    `json:"name"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}
