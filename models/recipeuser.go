package models

type RecipeUser struct {
	RID          string  `json:"rid"`
	UID          string  `json:"uid"`
	Rating       *int    `json:"rating"`
	Notes        *string `json:"notes"`
	CommentCount int     `json:"comment_count"`
	TimesCoooked int     `json:"times_cooked"`
}

type UserStats struct {
	TotalRecipes               int      `json:"total_recipes"`
	AvgRating                  *float64 `json:"avg_rating"`
	TotalTimesCoooked          int      `json:"total_times_cooked"`
	FavoriteRecipeRID          *string  `json:"favorite_recipe_rid"`
	FavoriteRecipeName         *string  `json:"favorite_recipe_name"`
	FavoriteRecipeTimesCoooked *int     `json:"favorite_recipe_times_cooked"`
	MostReviewedAuthorUID      *string  `json:"most_reviewed_author_uid"`
	MostReviewedAuthorUsername *string  `json:"most_reviewed_author_username"`
}
