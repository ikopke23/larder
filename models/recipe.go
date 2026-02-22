package models

import "time"

type RecipeIngredient struct {
	IID      string  `json:"iid,omitempty"`
	Name     string  `json:"name"`
	Quantity float64 `json:"quantity"`
	Unit     string  `json:"unit"`
}

type RecipeEquipment struct {
	EID  string `json:"eid,omitempty"`
	Name string `json:"name"`
}

type Recipe struct {
	RID          string             `json:"rid"`
	AuthorUID    string             `json:"author_uid"`
	Name         string             `json:"name"`
	Steps        []string           `json:"steps"`
	PrepTime     int                `json:"prep_time"`
	CookTime     int                `json:"cook_time"`
	Servings     int                `json:"servings"`
	StoryID      *string            `json:"story_id,omitempty"`
	DisableStory bool               `json:"disable_story"`
	Ingredients  []RecipeIngredient `json:"ingredients"`
	Equipment    []RecipeEquipment  `json:"equipment"`
	CreatedAt    time.Time          `json:"created_at"`
}
