package models

import "time"

type RecipeIngredient struct {
	IID      string  `json:"iid,omitempty"`
	Name     string  `json:"name"`
	Quantity float64 `json:"quantity"`
	Unit     string  `json:"unit"`
	Section  string  `json:"section"`
	Position int     `json:"position"`
}

type RecipeEquipment struct {
	EID  string `json:"eid,omitempty"`
	Name string `json:"name"`
}

type RecipeSection struct {
	SectionID string   `json:"section_id"`
	Title     string   `json:"title"`
	Steps     []string `json:"steps"`
	Position  int      `json:"position"`
}

type Recipe struct {
	RID            string             `json:"rid"`
	AuthorUID      string             `json:"author_uid"`
	AuthorUsername string             `json:"author_username"`
	Name           string             `json:"name"`
	Sections       []RecipeSection    `json:"sections"`
	PrepTime       int                `json:"prep_time"`
	CookTime       int                `json:"cook_time"`
	Servings       int                `json:"servings"`
	StoryID        *string            `json:"story_id,omitempty"`
	DisableStory   bool               `json:"disable_story"`
	Ingredients    []RecipeIngredient `json:"ingredients"`
	Equipment      []RecipeEquipment  `json:"equipment"`
	CreatedAt      time.Time          `json:"created_at"`
	IsPublic       bool               `json:"is_public"`
	Calories       int                `json:"calories"`
	Carbs          int                `json:"carbs"`
	Proteins       int                `json:"proteins"`
	Fats           int                `json:"fats"`
	// FamilyIDs are the non-system families this recipe is shared with. It is
	// the same shape the create/update bodies accept, so an edit can round-trip
	// a recipe's sharing without dropping it.
	FamilyIDs  []string `json:"family_ids"`
	Source     *string  `json:"source,omitempty"`
	ExternalID *string  `json:"external_id,omitempty"`
	MatchCount int      `json:"match_count,omitempty"`
}
