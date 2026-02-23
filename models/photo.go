package models

import "time"

type RecipePhoto struct {
	PID        string    `json:"pid"`
	RID        string    `json:"rid"`
	Name       string    `json:"name"`
	Link       string    `json:"link"`
	UploadedAt time.Time `json:"uploaded_at"`
}
