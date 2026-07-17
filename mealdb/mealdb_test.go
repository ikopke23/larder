package mealdb

import (
	"encoding/json"
	"testing"
)

// sample52772 mirrors the live lookup.php?i=52772 response, including the quirk
// that some unused ingredient slots are "" and others are JSON null. Decoding
// into map[string]string turns null into "", which is what mealFromMap relies on.
const sample52772 = `{"meals":[{
  "idMeal":"52772",
  "strMeal":"Teriyaki Chicken Casserole",
  "strCategory":"Chicken",
  "strArea":"Japanese",
  "strInstructions":"Preheat oven to 350 F.\r\nCombine soy sauce and water.\r\nBake 35 minutes.",
  "strMealThumb":"https://www.themealdb.com/images/media/meals/wvpsxx1468256321.jpg",
  "strYoutube":"https://www.youtube.com/watch?v=4aZr5hZXP_s",
  "strIngredient1":"soy sauce","strIngredient2":"water","strIngredient3":"brown sugar",
  "strIngredient4":"ground ginger","strIngredient5":"minced garlic","strIngredient6":"cornstarch",
  "strIngredient7":"chicken breasts","strIngredient8":"stir-fry vegetables","strIngredient9":"brown rice",
  "strIngredient10":"","strIngredient11":"","strIngredient12":"","strIngredient13":"","strIngredient14":"","strIngredient15":"",
  "strIngredient16":null,"strIngredient17":null,"strIngredient18":null,"strIngredient19":null,"strIngredient20":null,
  "strMeasure1":"3/4 cup","strMeasure2":"1/2 cup","strMeasure3":"1/4 cup",
  "strMeasure4":"1/2 teaspoon","strMeasure5":"1/2 teaspoon","strMeasure6":"4 Tablespoons",
  "strMeasure7":"2","strMeasure8":"1 (12 oz.)","strMeasure9":"3 cups",
  "strMeasure10":"","strMeasure11":"","strMeasure12":"","strMeasure13":"","strMeasure14":"","strMeasure15":"",
  "strMeasure16":null,"strMeasure17":null,"strMeasure18":null,"strMeasure19":null,"strMeasure20":null,
  "strSource":null
}]}`

// decodeSampleMeal parses the fixture the same way Client.Meal does.
func decodeSampleMeal(t *testing.T) *Meal {
	t.Helper()
	var resp struct {
		Meals []map[string]string `json:"meals"`
	}
	if err := json.Unmarshal([]byte(sample52772), &resp); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	if len(resp.Meals) != 1 {
		t.Fatalf("want 1 meal, got %d", len(resp.Meals))
	}
	return mealFromMap(resp.Meals[0])
}

func TestMealFromMap_StopsAtEmptyAndNullSlots(t *testing.T) {
	meal := decodeSampleMeal(t)

	if meal.ID != "52772" || meal.Name != "Teriyaki Chicken Casserole" {
		t.Fatalf("bad header: id=%q name=%q", meal.ID, meal.Name)
	}
	// 9 populated slots; slots 10-15 are "" and 16-20 are null — none counted.
	if got := len(meal.Ingredients); got != 9 {
		t.Fatalf("want 9 ingredients, got %d: %+v", got, meal.Ingredients)
	}
	if meal.Ingredients[0].Name != "soy sauce" || meal.Ingredients[0].Measure != "3/4 cup" {
		t.Fatalf("first ingredient wrong: %+v", meal.Ingredients[0])
	}
}

func TestToParsedRecipe_MapsIngredientsAndInstructions(t *testing.T) {
	pr := ToParsedRecipe(decodeSampleMeal(t))

	if pr.Name != "Teriyaki Chicken Casserole" {
		t.Fatalf("name = %q", pr.Name)
	}
	if pr.Servings != 1 {
		t.Fatalf("servings = %d, want default 1", pr.Servings)
	}
	if len(pr.Ingredients) != 9 {
		t.Fatalf("want 9 parsed ingredients, got %d", len(pr.Ingredients))
	}

	// "3/4 cup" + "soy sauce" should parse quantity + unit via the shared helper.
	first := pr.Ingredients[0]
	if first.Name != "soy sauce" || first.Quantity != 0.75 {
		t.Fatalf("first parsed ingredient wrong: %+v", first)
	}

	// Instructions collapse into one section split on CRLF into 3 steps.
	if len(pr.Sections) != 1 {
		t.Fatalf("want 1 section, got %d", len(pr.Sections))
	}
	if got := len(pr.Sections[0].Steps); got != 3 {
		t.Fatalf("want 3 steps, got %d: %+v", got, pr.Sections[0].Steps)
	}
}

func TestSplitInstructions_Empty(t *testing.T) {
	if got := splitInstructions("   \r\n  \n "); len(got) != 0 {
		t.Fatalf("want no steps for blank input, got %+v", got)
	}
}
