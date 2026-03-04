package models

import "time"

type Comment struct {
	CID            string    `json:"cid"`
	RecipeUID      string    `json:"recipe_uid"`
	AuthorUID      string    `json:"author_uid"`
	AuthorUsername string    `json:"author_username"`
	Body           string    `json:"body"`
	ParentCID      *string   `json:"parent_cid"`
	Hidden         bool      `json:"hidden"`
	CreatedAt      time.Time `json:"created_at"`
	Replies        []Comment `json:"replies,omitempty"`
}

type CommentWithRecipe struct {
	CID        string    `json:"cid"`
	RecipeUID  string    `json:"recipe_uid"`
	RecipeName string    `json:"recipe_name"`
	AuthorUID  string    `json:"author_uid"`
	Body       string    `json:"body"`
	Hidden     bool      `json:"hidden"`
	CreatedAt  time.Time `json:"created_at"`
}
