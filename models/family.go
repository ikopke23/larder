package models

import "time"

type Family struct {
	FID       string    `json:"fid"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type FamilyMember struct {
	UID      string `json:"uid"`
	Username string `json:"username"`
	FID      string `json:"fid"`
}
