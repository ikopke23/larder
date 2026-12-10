package parser

import (
	"math"
	"testing"
	"time"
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
	cases := []struct {
		name        string
		text        string
		first, last string
	}{
		{"markdown", "Pie\n\n## Ingredients\n\n### Crust\n2 cups flour\n1 cup butter\n\n### Filling\n4 apples\n1 cup sugar\n", "Crust", "Filling"},
		{"markdown-closing", "Pie\n\nIngredients\n### Crust ###\n2 cups flour\n1 cup butter\n### Filling ###\n4 apples\n1 cup sugar\n", "Crust", "Filling"},
		{"bold", "Pie\n\nIngredients\n**Crust**\n2 cups flour\n1 cup butter\n**Filling:**\n4 apples\n1 cup sugar\n", "Crust", "Filling"},
		{"bold-underscore", "Pie\n\nIngredients\n__Crust__\n2 cups flour\n1 cup butter\n__Filling__\n4 apples\n1 cup sugar\n", "Crust", "Filling"},
		{"for-no-colon", "Pie\n\nIngredients\nFor the crust\n2 cups flour\n1 cup butter\nFor the filling\n4 apples\n1 cup sugar\n", "For the crust", "For the filling"},
		// A bare title only counts between two groups, so the first group stays unsectioned.
		{"bare-title", "Pie\n\nIngredients\n\nCrust\n2 cups flour\n1 cup butter\n\nFilling\n4 apples\n1 cup sugar\n", "", "Filling"},
		{"bare-title-unicode", "Pie\n\nIngredients\n2 cups flour\n1 cup butter\n\nÉclair Cream\n4 apples\n1 cup sugar\n", "", "Éclair Cream"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := Parse(tc.text)
			if len(r.Ingredients) != 4 {
				t.Fatalf("got %d ingredients, want 4: %+v", len(r.Ingredients), r.Ingredients)
			}
			for i, ing := range r.Ingredients {
				want := tc.first
				if i >= 2 {
					want = tc.last
				}
				if ing.Section != want {
					t.Errorf("ingredient %q section = %q, want %q", ing.Name, ing.Section, want)
				}
			}
		})
	}
}

// Lines that look a bit like headers but aren't must not open a section.
func TestParseIngredients_NotHeaders(t *testing.T) {
	cases := map[string]string{
		"double-spaced unquantified":   "Soup\n\nIngredients\n\n2 cups stock\n\nSalt\n\n1 onion\n\n2 carrots\n",
		"unquantified first item":      "Soup\n\nIngredients\n\nOlive oil\n2 cups stock\n1 onion\n",
		"italic note":                  "Soup\n\nIngredients\n2 cups stock\n*optional*\n1 onion\n",
		"italic note with colon":       "Soup\n\nIngredients\n2 cups stock\n*Note: use low sodium*\n1 onion\n",
		"for with mid colon":           "Soup\n\nIngredients\n2 cups stock\nFor serving: lemon wedges\n1 onion\n",
		"mismatched bold":              "Soup\n\nIngredients\n2 cups stock\n**Garnish*\n1 onion\n",
		"lowercase bare title":         "Soup\n\nIngredients\n2 cups stock\n\ngarnish\n1 onion\n",
		"bare title not above an item": "Soup\n\nIngredients\n2 cups stock\n\nGarnish\n\n1 onion\n",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			for _, ing := range Parse(text).Ingredients {
				if ing.Section != "" {
					t.Errorf("ingredient %q got section %q, want none", ing.Name, ing.Section)
				}
			}
		})
	}
}

func TestParseIngredients_HTMLUnquantifiedFirstItem(t *testing.T) {
	page := `<html><body><h1>Soup</h1><h3>Ingredients</h3><ul><li>Olive oil</li><li>2 cups stock</li><li>1 onion</li></ul>` +
		`<ul><li><p>2 carrots</p></li><li><p>Salt</p></li><li><p>1 leek</p></li></ul></body></html>`
	for _, ing := range Parse(htmlToText([]byte(page))).Ingredients {
		if ing.Section != "" {
			t.Errorf("ingredient %q got section %q, want none", ing.Name, ing.Section)
		}
	}
}

func TestParseSteps_SectionHeaders(t *testing.T) {
	text := "Pie\n\nIngredients\n2 cups flour\n\nInstructions\n\nCrust\n1. Mix the flour and butter.\n2. Roll out the dough.\n\nFilling:\n1. Slice the apples thinly.\n" +
		"For best results use fresh apples\n"
	r := Parse(text)
	if len(r.Sections) != 2 {
		t.Fatalf("got %d step sections, want 2: %+v", len(r.Sections), r.Sections)
	}
	if r.Sections[0].Title != "Crust" || len(r.Sections[0].Steps) != 2 {
		t.Errorf("section 0 = %+v, want Crust with 2 steps", r.Sections[0])
	}
	// "For best results..." has no colon, so in the directions it is a step, not a header.
	if r.Sections[1].Title != "Filling" || len(r.Sections[1].Steps) != 2 {
		t.Errorf("section 1 = %+v, want Filling with 2 steps", r.Sections[1])
	}
}

func TestParseIngredients_SectionAfterEquipment(t *testing.T) {
	text := "Pie\n\nEquipment\nRolling pin\n\nFor the crust:\n2 cups flour\n1 cup butter\n"
	c := sectionCounts(Parse(text).Ingredients)
	if c["For the crust"] != 2 {
		t.Errorf("sections = %v, want 2 in \"For the crust\"", c)
	}
}

func TestParse_HeaderAfterIngredientsAndEquipmentStartsSteps(t *testing.T) {
	text := "Pie\n\nIngredients\n2 cups flour\n\nEquipment\nRolling pin\n\nFor the sauce:\n1. Simmer the tomatoes gently.\n"
	r := Parse(text)
	if len(r.Sections) != 1 || r.Sections[0].Title != "For the sauce" {
		t.Errorf("sections = %+v, want one step section titled \"For the sauce\"", r.Sections)
	}
	if c := sectionCounts(r.Ingredients); c[""] != 1 {
		t.Errorf("ingredient sections = %v, want flour unsectioned", c)
	}
}

func TestParseIngredients_ProseCancelsPendingHeader(t *testing.T) {
	text := "Pie\n\nFor the crust:\nThis is a lovely recipe my grandmother made.\n2 cups flour\n"
	if c := sectionCounts(Parse(text).Ingredients); c[""] != 1 {
		t.Errorf("sections = %v, want flour unsectioned", c)
	}
}

func TestDetectName_Decorated(t *testing.T) {
	cases := map[string]string{
		"**Apple Pie**\n2 cups flour\n":             "Apple Pie",
		"## Ingredients\nApple Pie\n2 cups flour\n": "Apple Pie",
		"# ##\nApple Pie\n":                         "Apple Pie",
	}
	for text, want := range cases {
		if got := Parse(text).Name; got != want {
			t.Errorf("Parse(%q).Name = %q, want %q", text, got, want)
		}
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
	// 3, not 2: unquantified "Salt" is kept as an ingredient, just never a header.
	if c[""] != 3 || len(c) != 1 {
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
	src := func(pairs ...string) []ParsedIngredient {
		var out []ParsedIngredient
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, ParsedIngredient{Name: pairs[i], Section: pairs[i+1]})
		}
		return out
	}
	cases := []struct {
		name   string
		target []ParsedIngredient
		source []ParsedIngredient
		want   []string
	}{
		{"repeated names in order",
			src("flour", "", "sugar", "", "butter", "", "sugar", ""),
			src("flour", "Cake", "sugar", "Cake", "butter", "Frosting", "Sugar", "Frosting"),
			[]string{"Cake", "Cake", "Frosting", "Frosting"}},
		{"out of order item does not shift the rest",
			src("salt", "", "flour", "", "butter", ""),
			src("flour", "Cake", "butter", "Frosting", "salt", "Frosting"),
			[]string{"Frosting", "Cake", "Frosting"}},
		{"existing section kept",
			src("flour", "Existing", "sugar", ""),
			src("flour", "Cake", "sugar", "Cake"),
			[]string{"Existing", "Cake"}},
		{"unmatched name left empty",
			src("flour", "", "saffron", "", "sugar", ""),
			src("flour", "Cake", "sugar", "Cake"),
			[]string{"Cake", "", "Cake"}},
		{"source without sections",
			src("flour", "", "sugar", ""),
			src("flour", "", "sugar", ""),
			[]string{"", ""}},
		{"too few matches",
			src("flour", "", "sugar", "", "eggs", ""),
			src("flour", "Notes", "rice", "Notes"),
			[]string{"", "", ""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			backfillIngredientSections(tc.target, tc.source)
			for i, w := range tc.want {
				if tc.target[i].Section != w {
					t.Errorf("target[%d] (%s).Section = %q, want %q", i, tc.target[i].Name, tc.target[i].Section, w)
				}
			}
		})
	}
}

func TestBackfillIngredientSections_LargeDisjointInputIsFast(t *testing.T) {
	target := make([]ParsedIngredient, 60000)
	source := make([]ParsedIngredient, 60000)
	for i := range target {
		target[i] = ParsedIngredient{Name: "A"}
		source[i] = ParsedIngredient{Name: "B", Section: "X"}
	}
	start := time.Now()
	backfillIngredientSections(target, source)
	if d := time.Since(start); d > time.Second {
		t.Errorf("backfill took %v on disjoint 60k×60k input, want linear time", d)
	}
}

func TestMapJSONLD_BackfillsSectionsFromHTML(t *testing.T) {
	page := `<html><body><h1>Apple Pie</h1><h4>Crust</h4><ul><li>2 cups flour</li><li>1 cup butter</li></ul>` +
		`<h4>Filling</h4><ul><li>4 apples</li><li>1 cup sugar</li></ul></body></html>`
	ld := map[string]any{
		"name":             "Apple Pie",
		"recipeIngredient": []any{"2 cups flour", "1 cup butter", "4 apples", "1 cup sugar"},
	}
	r := mapJSONLD(ld, []byte(page))
	want := []string{"Crust", "Crust", "Filling", "Filling"}
	if len(r.Ingredients) != len(want) {
		t.Fatalf("got %d ingredients, want %d", len(r.Ingredients), len(want))
	}
	for i, w := range want {
		if r.Ingredients[i].Section != w {
			t.Errorf("ingredient %q section = %q, want %q", r.Ingredients[i].Name, r.Ingredients[i].Section, w)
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

// Ingredients with no quantity used to be dropped on import ("fresh basil"
// vanished from a pasted recipe). Inside an Ingredients block they are kept as
// name-only ingredients. Notes and prose are still skipped.
func TestParseIngredients_Unquantified(t *testing.T) {
	text := "Tomato Soup\n\nIngredients\nFor the soup:\n2 tbsp olive oil\nSalt and pepper, to taste\n" +
		"For the garnish:\n2 tbsp cream\nfresh basil\n*optional*\nNote: use low sodium stock\n" +
		"Any good canned tomatoes will work fine here, even the cheap ones\nServe it hot.\n\n" +
		"Instructions\n1. Heat the oil and soften the onion.\n"
	got := Parse(text).Ingredients

	type want struct{ name, section string }
	wants := []want{
		{"olive oil", "For the soup"},
		{"Salt and pepper, to taste", "For the soup"},
		{"cream", "For the garnish"},
		{"fresh basil", "For the garnish"},
	}
	if len(got) != len(wants) {
		names := make([]string, len(got))
		for i, g := range got {
			names[i] = g.Name
		}
		t.Fatalf("got %d ingredients %q, want %d", len(got), names, len(wants))
	}
	for i, w := range wants {
		if got[i].Name != w.name || got[i].Section != w.section {
			t.Errorf("ingredient %d = {%q, %q}, want {%q, %q}", i, got[i].Name, got[i].Section, w.name, w.section)
		}
	}
	if got[3].Quantity != 0 || got[3].Unit != "" {
		t.Errorf("fresh basil: quantity %v unit %q, want 0 and empty", got[3].Quantity, got[3].Unit)
	}
}
