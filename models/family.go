package models

import "time"

type Family struct {
	FID       string    `json:"fid"`
	Name      string    `json:"name"`
	IsSystem  bool      `json:"is_system"`
	CreatedAt time.Time `json:"created_at"`
}

type FamilyMember struct {
	UID         string `json:"uid"`
	Username    string `json:"username"`
	FID         string `json:"fid"`
	Role        string `json:"role"`
	RecipeCount int    `json:"recipe_count"`
}

type FamilyWithMeta struct {
	FID         string `json:"fid"`
	Name        string `json:"name"`
	MemberCount int    `json:"member_count"`
	RecipeCount int    `json:"recipe_count"`
	MyRole      string `json:"my_role"`
}
