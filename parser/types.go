package parser

// ParsedRecipe is the structured result of importing a recipe from text or URL.
type ParsedRecipe struct {
	Name        string             `json:"name"`
	PrepTime    int                `json:"prep_time"`
	CookTime    int                `json:"cook_time"`
	Servings    int                `json:"servings"`
	Ingredients []ParsedIngredient `json:"ingredients"`
	Equipment   []ParsedEquipment  `json:"equipment"`
	Sections    []ParsedSection    `json:"sections"`
	Warnings    []string           `json:"warnings"`
}

type ParsedIngredient struct {
	Name     string  `json:"name"`
	Quantity float64 `json:"quantity"`
	Unit     string  `json:"unit"`
	Section  string  `json:"section"`
}

type ParsedEquipment struct {
	Name string `json:"name"`
}

type ParsedSection struct {
	Title    string   `json:"title"`
	Steps    []string `json:"steps"`
	Position int      `json:"position"`
}
