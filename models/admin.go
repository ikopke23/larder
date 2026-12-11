package models

import "time"

// AdminWindowCounts is a total plus the rows created in the last 7 and 30 days.
type AdminWindowCounts struct {
	Total   int `json:"total"`
	Last7d  int `json:"last_7d"`
	Last30d int `json:"last_30d"`
}

// AdminTotalCount is a bare total.
type AdminTotalCount struct {
	Total int `json:"total"`
}

// AdminMetrics is the site-wide usage summary shown on the admin page. System
// users and families are excluded; recipes are split by whether their author
// is a system (import) account.
type AdminMetrics struct {
	Users           AdminWindowCounts `json:"users"`
	UserRecipes     AdminWindowCounts `json:"user_recipes"`
	ImportedRecipes AdminWindowCounts `json:"imported_recipes"`
	Families        AdminTotalCount   `json:"families"`
}

// AdminUser is one row of the admin user list. It deliberately carries no
// email or password fields.
type AdminUser struct {
	UID       string    `json:"uid"`
	Username  string    `json:"username"`
	CreatedAt time.Time `json:"created_at"`
	IsAdmin   bool      `json:"is_admin"`
	IsSystem  bool      `json:"is_system"`
}

// AdminFamily is one row of the admin family table.
type AdminFamily struct {
	FID         string    `json:"fid"`
	Name        string    `json:"name"`
	CreatedAt   time.Time `json:"created_at"`
	IsSystem    bool      `json:"is_system"`
	MemberCount int       `json:"member_count"`
	RecipeCount int       `json:"recipe_count"`
}

// Page is a paged list response.
type Page[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}
