package parser

import (
	"math"
	"testing"
)

func approx(a, b float64) bool {
	return math.Abs(a-b) < 0.001
}

// AC-2: fraction normalisation
func TestParseQuantity_Unicode(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"½", 0.5},
		{"¼", 0.25},
		{"¾", 0.75},
		{"⅓", 1.0 / 3},
		{"⅔", 2.0 / 3},
		{"⅛", 0.125},
	}
	for _, c := range cases {
		got := parseQuantity(c.in)
		if !approx(got, c.want) {
			t.Errorf("parseQuantity(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestParseQuantity_Slash(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"1/2", 0.5},
		{"3/4", 0.75},
		{"2/3", 2.0 / 3},
		{"1/4", 0.25},
	}
	for _, c := range cases {
		got := parseQuantity(c.in)
		if !approx(got, c.want) {
			t.Errorf("parseQuantity(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestParseQuantity_Mixed(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"2½", 2.5},
		{"1 1/2", 1.5},
		{"2 1/4", 2.25},
		{"3¾", 3.75},
	}
	for _, c := range cases {
		got := parseQuantity(c.in)
		if !approx(got, c.want) {
			t.Errorf("parseQuantity(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// AC-1: basic ingredient detection
func TestParseIngredientLine_Basic(t *testing.T) {
	ing, ok := parseIngredientLine("2 cups all-purpose flour", "")
	if !ok {
		t.Fatal("expected ingredient parse to succeed")
	}
	if !approx(ing.Quantity, 2) {
		t.Errorf("quantity = %v, want 2", ing.Quantity)
	}
	if ing.Unit != "cup" {
		t.Errorf("unit = %q, want cup", ing.Unit)
	}
	if ing.Name != "all-purpose flour" {
		t.Errorf("name = %q, want all-purpose flour", ing.Name)
	}
}

func TestParseIngredientLine_HalfCup(t *testing.T) {
	ing, ok := parseIngredientLine("½ cup butter", "")
	if !ok {
		t.Fatal("expected ingredient parse to succeed")
	}
	if !approx(ing.Quantity, 0.5) {
		t.Errorf("quantity = %v, want 0.5", ing.Quantity)
	}
}

func TestParseIngredientLine_SlashFraction(t *testing.T) {
	ing, ok := parseIngredientLine("1/2 tsp salt", "")
	if !ok {
		t.Fatal("expected ingredient parse to succeed")
	}
	if !approx(ing.Quantity, 0.5) {
		t.Errorf("quantity = %v, want 0.5", ing.Quantity)
	}
	if ing.Unit != "tsp" {
		t.Errorf("unit = %q, want tsp", ing.Unit)
	}
}

func TestParseIngredientLine_Unitless(t *testing.T) {
	ing, ok := parseIngredientLine("3 large eggs", "")
	if !ok {
		t.Fatal("expected ingredient parse to succeed for unitless quantity")
	}
	if !approx(ing.Quantity, 3) {
		t.Errorf("quantity = %v, want 3", ing.Quantity)
	}
}

func TestParseIngredientLine_BulletPrefix(t *testing.T) {
	ing, ok := parseIngredientLine("- 2 cups milk", "")
	if !ok {
		t.Fatal("expected ingredient parse with bullet prefix")
	}
	if !approx(ing.Quantity, 2) {
		t.Errorf("quantity = %v, want 2", ing.Quantity)
	}
}

// AC-3: ingredient sections
func TestParseIngredients_Sections(t *testing.T) {
	text := `Chocolate Cake

Ingredients:

For the batter:
2 cups flour
1 cup sugar

For the frosting:
1 cup butter
2 cups powdered sugar

Instructions:
1. Mix batter ingredients.
2. Bake at 350F.
`
	result := Parse(text)
	if len(result.Ingredients) == 0 {
		t.Fatal("expected ingredients, got none")
	}
	// Check that section labels are set
	var batterIngs, frostingIngs int
	for _, ing := range result.Ingredients {
		if ing.Section == "For the batter" {
			batterIngs++
		}
		if ing.Section == "For the frosting" {
			frostingIngs++
		}
	}
	if batterIngs == 0 {
		t.Error("expected ingredients in 'For the batter' section")
	}
	if frostingIngs == 0 {
		t.Error("expected ingredients in 'For the frosting' section")
	}
}

// AC-4: equipment detection via keywords
func TestEquipmentDetection_Keyword(t *testing.T) {
	lines := []string{"large mixing bowl", "cast iron skillet"}
	equip := detectEquipment(lines)
	if len(equip) == 0 {
		t.Fatal("expected equipment items, got none")
	}
	found := map[string]bool{}
	for _, e := range equip {
		found[e.Name] = true
	}
	if !found["large mixing bowl"] && !found["cast iron skillet"] {
		t.Errorf("expected mixing bowl or cast iron skillet in equipment, got %v", equip)
	}
}

func TestEquipmentDetection_InEquipBlock(t *testing.T) {
	lines := []string{"Equipment:", "- large pot", "- wooden spoon"}
	equip := detectEquipment(lines)
	if len(equip) == 0 {
		t.Fatal("expected equipment from Equipment: block")
	}
}

// Step detection
func TestStepDetection_Numbered(t *testing.T) {
	text := `Pasta

Ingredients:
200g pasta
1 tsp salt

Instructions:
1. Boil water in a large pot.
2. Add salt and pasta.
3. Cook for 10 minutes.
`
	result := Parse(text)
	if len(result.Sections) == 0 {
		t.Fatal("expected sections, got none")
	}
	sec := result.Sections[0]
	if len(sec.Steps) == 0 {
		t.Fatal("expected steps, got none")
	}
	// Steps should not start with numbers
	for _, step := range sec.Steps {
		if len(step) > 2 && step[0] >= '1' && step[0] <= '9' && step[1] == '.' {
			t.Errorf("step should not start with number: %q", step)
		}
	}
}

// Metadata detection
func TestDetectMetadata_Times(t *testing.T) {
	text := "Prep: 15 min\nCook: 30 minutes\nServes 4"
	prep, cook, servings := detectMetadata(text)
	if prep != 15 {
		t.Errorf("prep = %d, want 15", prep)
	}
	if cook != 30 {
		t.Errorf("cook = %d, want 30", cook)
	}
	if servings != 4 {
		t.Errorf("servings = %d, want 4", servings)
	}
}

func TestDetectMetadata_HourConversion(t *testing.T) {
	text := "Prep: 1 hour\nCook: 2 hours"
	prep, cook, _ := detectMetadata(text)
	if prep != 60 {
		t.Errorf("prep = %d, want 60", prep)
	}
	if cook != 120 {
		t.Errorf("cook = %d, want 120", cook)
	}
}

func TestDetectMetadata_Makes(t *testing.T) {
	text := "Makes 48 cookies"
	_, _, servings := detectMetadata(text)
	if servings != 48 {
		t.Errorf("servings = %d, want 48", servings)
	}
}

// ISO duration parsing (used by JSON-LD)
func TestParseDuration(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"PT15M", 15},
		{"PT1H", 60},
		{"PT1H30M", 90},
		{"PT20M", 20},
		{"PT2H15M", 135},
	}
	for _, c := range cases {
		got := parseDurationMinutes(c.in)
		if got != c.want {
			t.Errorf("parseDurationMinutes(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

// AC-9: graceful handling of empty input
func TestParseEmpty(t *testing.T) {
	result := Parse("")
	if result == nil {
		t.Fatal("Parse returned nil")
	}
	if result.Ingredients == nil {
		t.Error("Ingredients should not be nil")
	}
	if result.Sections == nil {
		t.Error("Sections should not be nil")
	}
	if len(result.Warnings) == 0 {
		t.Error("expected warnings for empty input")
	}
}

func TestParseEmpty_DefaultServings(t *testing.T) {
	result := Parse("")
	if result.Servings != 1 {
		t.Errorf("default servings = %d, want 1", result.Servings)
	}
}

// Full recipe parse test
func TestParseFull_ChocolateChipCookies(t *testing.T) {
	text := `Chocolate Chip Cookies

Prep: 15 min
Cook: 12 min
Makes 48 cookies

Ingredients:
2 1/4 cups all-purpose flour
1 tsp baking soda
1 tsp salt
1 cup butter, softened
3/4 cup granulated sugar
3/4 cup packed brown sugar
2 large eggs
2 tsp vanilla extract
2 cups chocolate chips

Instructions:
1. Preheat oven to 375 degrees.
2. Mix flour, baking soda and salt in a bowl.
3. Beat butter and both sugars until creamy.
4. Add eggs and vanilla to butter mixture.
5. Gradually blend in flour mixture.
6. Stir in chocolate chips.
7. Drop by spoonfuls onto baking sheets.
8. Bake 9-11 minutes.
`
	result := Parse(text)

	if result.Name != "Chocolate Chip Cookies" {
		t.Errorf("name = %q, want Chocolate Chip Cookies", result.Name)
	}
	if result.PrepTime != 15 {
		t.Errorf("prep = %d, want 15", result.PrepTime)
	}
	if result.CookTime != 12 {
		t.Errorf("cook = %d, want 12", result.CookTime)
	}
	if result.Servings != 48 {
		t.Errorf("servings = %d, want 48", result.Servings)
	}
	if len(result.Ingredients) == 0 {
		t.Error("expected ingredients")
	}
	if len(result.Sections) == 0 {
		t.Error("expected sections")
	}
	if len(result.Sections) > 0 && len(result.Sections[0].Steps) == 0 {
		t.Error("expected steps in first section")
	}

	// Check flour quantity
	for _, ing := range result.Ingredients {
		if ing.Name == "all-purpose flour" {
			if !approx(ing.Quantity, 2.25) {
				t.Errorf("flour quantity = %v, want 2.25", ing.Quantity)
			}
			if ing.Unit != "cup" {
				t.Errorf("flour unit = %q, want cup", ing.Unit)
			}
		}
	}
}

func sectionCounts(ings []ParsedIngredient) map[string]int {
	m := map[string]int{}
	for _, ing := range ings {
		m[ing.Section]++
	}
	return m
}

func TestParseIngredients_SectionHeaderFormats(t *testing.T) {
	cases := map[string]string{
		"markdown":     "Pie\n\n## Ingredients\n\n### Crust\n2 cups flour\n1 cup butter\n\n### Filling\n4 apples\n1 cup sugar\n",
		"bold":         "Pie\n\nIngredients\n**Crust**\n2 cups flour\n1 cup butter\n**Filling:**\n4 apples\n1 cup sugar\n",
		"for-no-colon": "Pie\n\nIngredients\nFor the crust\n2 cups flour\n1 cup butter\nFor the filling\n4 apples\n1 cup sugar\n",
		"bare-title":   "Pie\n\nIngredients\n\nCrust\n2 cups flour\n1 cup butter\n\nFilling\n4 apples\n1 cup sugar\n",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			r := Parse(text)
			c := sectionCounts(r.Ingredients)
			crust, filling := "Crust", "Filling"
			if name == "for-no-colon" {
				crust, filling = "For the crust", "For the filling"
			}
			if c[crust] != 2 || c[filling] != 2 {
				t.Errorf("sections = %v, want 2 in %q and 2 in %q", c, crust, filling)
			}
		})
	}
}

func TestParseIngredients_SectionBeforeFirstIngredient(t *testing.T) {
	// No explicit "Ingredients" header: the first group header precedes the list.
	text := "Cake\n\nFor the batter:\n2 cups flour\n1 cup sugar\n\nFor the frosting:\n1 cup butter\n"
	c := sectionCounts(Parse(text).Ingredients)
	if c["For the batter"] != 2 || c["For the frosting"] != 1 {
		t.Errorf("sections = %v", c)
	}
}

func TestParseIngredients_UnquantifiedLineNotHeader(t *testing.T) {
	// "Salt" mid-list (no blank line before) must not start a new section.
	text := "Soup\n\nIngredients\n2 cups stock\nSalt\n1 onion\n"
	c := sectionCounts(Parse(text).Ingredients)
	if c[""] != 2 || len(c) != 1 {
		t.Errorf("sections = %v, want all ingredients unsectioned", c)
	}
}

func TestParseIngredients_TitleNotSection(t *testing.T) {
	text := "# Apple Pie\n\n2 cups flour\n4 apples\n"
	r := Parse(text)
	if r.Name != "Apple Pie" {
		t.Errorf("name = %q", r.Name)
	}
	if c := sectionCounts(r.Ingredients); c[""] != 2 {
		t.Errorf("sections = %v, want title not used as section", c)
	}
}

func TestBackfillIngredientSections(t *testing.T) {
	target := []ParsedIngredient{{Name: "flour"}, {Name: "sugar"}, {Name: "butter"}, {Name: "sugar"}}
	source := []ParsedIngredient{
		{Name: "flour", Section: "Cake"}, {Name: "sugar", Section: "Cake"},
		{Name: "butter", Section: "Frosting"}, {Name: "Sugar", Section: "Frosting"},
	}
	backfillIngredientSections(target, source)
	want := []string{"Cake", "Cake", "Frosting", "Frosting"}
	for i, w := range want {
		if target[i].Section != w {
			t.Errorf("target[%d].Section = %q, want %q", i, target[i].Section, w)
		}
	}
}

func TestHTMLGroupHeadingsBecomeSections(t *testing.T) {
	page := `<html><body><h1>Apple Pie</h1><div class="wprm-recipe-ingredient-group"><h4>Crust</h4><ul><li>2 cups flour</li><li>1 cup butter</li></ul></div>` +
		`<div class="wprm-recipe-ingredient-group"><h4>Filling</h4><ul><li>4 apples</li><li>1 cup sugar</li></ul></div></body></html>`
	c := sectionCounts(Parse(htmlToText([]byte(page))).Ingredients)
	if c["Crust"] != 2 || c["Filling"] != 2 {
		t.Errorf("sections = %v", c)
	}
}
