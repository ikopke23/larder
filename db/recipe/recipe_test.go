package recipe

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	dbfamily "github.com/ikopke23/larder/db/family"
	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	_ = godotenv.Load("../../.env")
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("connect to db: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func createTestUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var uid string
	err := pool.QueryRow(context.Background(),
		`INSERT INTO users (username, email, password_hash, password_salt)
         VALUES ($1, $2, 'h', 's') RETURNING uid`,
		"testrecipeuser_"+suffix, "testrecipe_"+suffix+"@example.com",
	).Scan(&uid)
	if err != nil {
		t.Fatalf("createTestUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", uid)
	})
	return uid
}

func singleSection(steps ...string) []models.RecipeSection {
	if steps == nil {
		steps = []string{}
	}
	return []models.RecipeSection{{Title: "", Steps: steps, Position: 0}}
}

func TestCreateRecipe(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Pasta", singleSection("boil water", "cook pasta"), 5, 15, 4, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("CreateRecipe: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})

	if r.RID == "" {
		t.Error("expected non-empty RID")
	}
	if r.AuthorUID != uid {
		t.Errorf("AuthorUID: got %q, want %q", r.AuthorUID, uid)
	}
	if r.Name != "Pasta" {
		t.Errorf("Name: got %q, want %q", r.Name, "Pasta")
	}
	if r.PrepTime != 5 {
		t.Errorf("PrepTime: got %d, want 5", r.PrepTime)
	}
	if r.Servings != 4 {
		t.Errorf("Servings: got %d, want 4", r.Servings)
	}
}

func TestGetRecipe(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	created, err := CreateRecipe(pool, uid, "Soup", singleSection("boil"), 2, 20, 2, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup CreateRecipe: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", created.RID)
	})

	got, err := GetRecipe(pool, created.RID)
	if err != nil {
		t.Fatalf("GetRecipe: %v", err)
	}
	if got.RID != created.RID {
		t.Errorf("RID mismatch: got %q, want %q", got.RID, created.RID)
	}
	if got.Name != "Soup" {
		t.Errorf("Name: got %q, want %q", got.Name, "Soup")
	}
}

func TestListRecipes(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Listable Dish", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})

	// No filters
	list, err := ListRecipes(pool, "", nil, "", uid)
	if err != nil {
		t.Fatalf("ListRecipes: %v", err)
	}
	found := false
	for _, rec := range list {
		if rec.RID == r.RID {
			found = true
			break
		}
	}
	if !found {
		t.Error("created recipe not found in unfiltered list")
	}

	// Name filter — should find it
	filtered, err := ListRecipes(pool, "Listable", nil, "", uid)
	if err != nil {
		t.Fatalf("ListRecipes (name filter): %v", err)
	}
	found = false
	for _, rec := range filtered {
		if rec.RID == r.RID {
			found = true
			break
		}
	}
	if !found {
		t.Error("recipe not found with matching name filter")
	}

	// Name filter — should not find it
	none, err := ListRecipes(pool, "zzz_no_match_zzz", nil, "", uid)
	if err != nil {
		t.Fatalf("ListRecipes (no-match filter): %v", err)
	}
	for _, rec := range none {
		if rec.RID == r.RID {
			t.Error("recipe unexpectedly found with non-matching name filter")
		}
	}
}

func TestListRecipesByIngredients(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	eggName := "egg" + suffix
	flourName := "flour" + suffix
	butterName := "butter" + suffix

	newIngredient := func(name string) string {
		var iid string
		err := pool.QueryRow(context.Background(),
			`INSERT INTO ingredient (name) VALUES ($1)
             ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name RETURNING iid`, name,
		).Scan(&iid)
		if err != nil {
			t.Fatalf("insert ingredient %q: %v", name, err)
		}
		return iid
	}
	eggIID := newIngredient(eggName)
	flourIID := newIngredient(flourName)
	butterIID := newIngredient(butterName)

	// full: has both searched ingredients
	full, err := CreateRecipe(pool, uid, "Full Match "+suffix, singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup full: %v", err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", full.RID) })
	if err := AddIngredientToRecipe(pool, full.RID, eggIID, 1, "", "", 0); err != nil {
		t.Fatalf("add egg to full: %v", err)
	}
	if err := AddIngredientToRecipe(pool, full.RID, flourIID, 1, "", "", 1); err != nil {
		t.Fatalf("add flour to full: %v", err)
	}

	// partial: has only one searched ingredient
	partial, err := CreateRecipe(pool, uid, "Partial Match "+suffix, singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup partial: %v", err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", partial.RID) })
	if err := AddIngredientToRecipe(pool, partial.RID, eggIID, 1, "", "", 0); err != nil {
		t.Fatalf("add egg to partial: %v", err)
	}

	// none: has neither searched ingredient
	none, err := CreateRecipe(pool, uid, "No Match "+suffix, singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup none: %v", err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", none.RID) })
	if err := AddIngredientToRecipe(pool, none.RID, butterIID, 1, "", "", 0); err != nil {
		t.Fatalf("add butter to none: %v", err)
	}

	results, err := ListRecipes(pool, "", []string{eggName, flourName}, "", uid)
	if err != nil {
		t.Fatalf("ListRecipes by ingredients: %v", err)
	}

	byRID := map[string]models.Recipe{}
	for _, r := range results {
		byRID[r.RID] = r
	}

	if r, ok := byRID[full.RID]; !ok {
		t.Error("full-match recipe missing from results")
	} else if r.MatchCount != 2 {
		t.Errorf("full MatchCount: got %d, want 2", r.MatchCount)
	}
	if r, ok := byRID[partial.RID]; !ok {
		t.Error("partial-match recipe missing from results")
	} else if r.MatchCount != 1 {
		t.Errorf("partial MatchCount: got %d, want 1", r.MatchCount)
	}
	if _, ok := byRID[none.RID]; ok {
		t.Error("no-match recipe should be excluded from results")
	}

	// Ordering: full match (2) sorts before partial match (1).
	idxFull, idxPartial := -1, -1
	for i, r := range results {
		switch r.RID {
		case full.RID:
			idxFull = i
		case partial.RID:
			idxPartial = i
		}
	}
	if idxFull >= 0 && idxPartial >= 0 && idxFull > idxPartial {
		t.Errorf("expected full match before partial: idxFull=%d idxPartial=%d", idxFull, idxPartial)
	}
}

func TestUpdateRecipe(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Old Name", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})

	updated, err := UpdateRecipe(pool, r.RID, "New Name", singleSection("step1"), 10, 30, 6, 500, 50, 30, 20)
	if err != nil {
		t.Fatalf("UpdateRecipe: %v", err)
	}
	if updated.Name != "New Name" {
		t.Errorf("Name: got %q, want %q", updated.Name, "New Name")
	}
	if updated.PrepTime != 10 {
		t.Errorf("PrepTime: got %d, want 10", updated.PrepTime)
	}
	if updated.Servings != 6 {
		t.Errorf("Servings: got %d, want 6", updated.Servings)
	}
}

func TestDeleteRecipe(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Delete Me", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	if err := DeleteRecipe(pool, r.RID); err != nil {
		t.Fatalf("DeleteRecipe: %v", err)
	}

	_, err = GetRecipe(pool, r.RID)
	if err == nil {
		t.Fatal("expected error after deleting recipe, got nil")
	}
}

func TestAddIngredientToRecipe(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Ingredient Test", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup CreateRecipe: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})

	var iid string
	err = pool.QueryRow(context.Background(),
		`INSERT INTO ingredient (name) VALUES ('testflour') ON CONFLICT (name) DO UPDATE SET name=EXCLUDED.name RETURNING iid`,
	).Scan(&iid)
	if err != nil {
		t.Fatalf("setup ingredient: %v", err)
	}

	if err := AddIngredientToRecipe(pool, r.RID, iid, 2.5, "cups", "", 0); err != nil {
		t.Fatalf("AddIngredientToRecipe: %v", err)
	}

	got, err := GetRecipe(pool, r.RID)
	if err != nil {
		t.Fatalf("GetRecipe: %v", err)
	}
	if len(got.Ingredients) != 1 {
		t.Fatalf("expected 1 ingredient, got %d", len(got.Ingredients))
	}
	if got.Ingredients[0].IID != iid {
		t.Errorf("IID mismatch: got %q, want %q", got.Ingredients[0].IID, iid)
	}
	if got.Ingredients[0].Quantity != 2.5 {
		t.Errorf("Quantity: got %v, want 2.5", got.Ingredients[0].Quantity)
	}
}

func TestClearRecipeIngredients(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Clear Ing Test", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})

	var iid string
	pool.QueryRow(context.Background(),
		`INSERT INTO ingredient (name) VALUES ('testsugar') ON CONFLICT (name) DO UPDATE SET name=EXCLUDED.name RETURNING iid`,
	).Scan(&iid)

	_ = AddIngredientToRecipe(pool, r.RID, iid, 1, "tsp", "", 0)

	if err := ClearRecipeIngredients(pool, r.RID); err != nil {
		t.Fatalf("ClearRecipeIngredients: %v", err)
	}

	got, err := GetRecipe(pool, r.RID)
	if err != nil {
		t.Fatalf("GetRecipe: %v", err)
	}
	if len(got.Ingredients) != 0 {
		t.Errorf("expected 0 ingredients after clear, got %d", len(got.Ingredients))
	}
}

func TestSetRecipeSections(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Section Test", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})

	sections := []models.RecipeSection{
		{Title: "Prep", Steps: []string{"chop onions", "mince garlic"}, Position: 0},
		{Title: "Cook", Steps: []string{"heat oil", "add veggies"}, Position: 1},
	}
	if err := SetRecipeSections(pool, r.RID, sections); err != nil {
		t.Fatalf("SetRecipeSections: %v", err)
	}

	got, err := GetRecipe(pool, r.RID)
	if err != nil {
		t.Fatalf("GetRecipe: %v", err)
	}
	if len(got.Sections) != 2 {
		t.Fatalf("expected 2 sections, got %d", len(got.Sections))
	}
	if got.Sections[0].Title != "Prep" {
		t.Errorf("section[0].Title: got %q, want %q", got.Sections[0].Title, "Prep")
	}
	if len(got.Sections[0].Steps) != 2 {
		t.Errorf("section[0] step count: got %d, want 2", len(got.Sections[0].Steps))
	}
	if got.Sections[1].Title != "Cook" {
		t.Errorf("section[1].Title: got %q, want %q", got.Sections[1].Title, "Cook")
	}
}

func TestSetRecipeSectionsReplace(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Replace Section Test", singleSection("step1"), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})

	// Replace with two sections
	two := []models.RecipeSection{
		{Title: "A", Steps: []string{"a1"}, Position: 0},
		{Title: "B", Steps: []string{"b1"}, Position: 1},
	}
	if err := SetRecipeSections(pool, r.RID, two); err != nil {
		t.Fatalf("SetRecipeSections (replace): %v", err)
	}

	got, err := GetRecipe(pool, r.RID)
	if err != nil {
		t.Fatalf("GetRecipe: %v", err)
	}
	if len(got.Sections) != 2 {
		t.Errorf("expected 2 sections after replace, got %d", len(got.Sections))
	}
}

func TestGetRecipeLoadsSections(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Load Sections Test", singleSection("step one", "step two"), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})

	got, err := GetRecipe(pool, r.RID)
	if err != nil {
		t.Fatalf("GetRecipe: %v", err)
	}
	if len(got.Sections) == 0 {
		t.Fatal("expected non-empty Sections, got empty")
	}
	if len(got.Sections[0].Steps) != 2 {
		t.Errorf("expected 2 steps in section, got %d", len(got.Sections[0].Steps))
	}
	if got.Sections[0].Steps[0] != "step one" {
		t.Errorf("step[0]: got %q, want %q", got.Sections[0].Steps[0], "step one")
	}
}

func TestRecipeSectionOrdering(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Ordering Test", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})

	// Insert with out-of-order positions
	sections := []models.RecipeSection{
		{Title: "Third", Steps: []string{"c"}, Position: 2},
		{Title: "First", Steps: []string{"a"}, Position: 0},
		{Title: "Second", Steps: []string{"b"}, Position: 1},
	}
	if err := SetRecipeSections(pool, r.RID, sections); err != nil {
		t.Fatalf("SetRecipeSections: %v", err)
	}

	got, err := GetRecipe(pool, r.RID)
	if err != nil {
		t.Fatalf("GetRecipe: %v", err)
	}
	if len(got.Sections) != 3 {
		t.Fatalf("expected 3 sections, got %d", len(got.Sections))
	}
	if got.Sections[0].Title != "First" {
		t.Errorf("section[0].Title: got %q, want %q", got.Sections[0].Title, "First")
	}
	if got.Sections[1].Title != "Second" {
		t.Errorf("section[1].Title: got %q, want %q", got.Sections[1].Title, "Second")
	}
	if got.Sections[2].Title != "Third" {
		t.Errorf("section[2].Title: got %q, want %q", got.Sections[2].Title, "Third")
	}
}

func TestRecipeSectionsClearedOnDelete(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Cascade Delete Test", singleSection("step1"), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	if err := DeleteRecipe(pool, r.RID); err != nil {
		t.Fatalf("DeleteRecipe: %v", err)
	}

	var count int
	err = pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM recipe_section WHERE rid = $1`, r.RID,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count sections: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0 sections after recipe delete, got %d", count)
	}
}

func TestListRecipesIsPublicField(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Public Field Test", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})

	got, err := GetRecipe(pool, r.RID)
	if err != nil {
		t.Fatalf("GetRecipe: %v", err)
	}
	if got.IsPublic {
		t.Error("expected IsPublic=false for recipe with no Public family entry")
	}
}

func TestListRecipesByUser(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r1, err := CreateRecipe(pool, uid, "Recipe Alpha", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup r1: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r1.RID)
	})

	r2, err := CreateRecipe(pool, uid, "Recipe Beta", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup r2: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r2.RID)
	})

	// Mark r1 as cooked 5 times via recipe_user
	pool.Exec(context.Background(),
		`INSERT INTO recipe_user (rid, uid, times_cooked) VALUES ($1, $2, 5)
         ON CONFLICT (rid, uid) DO UPDATE SET times_cooked = 5`,
		r1.RID, uid)

	// sort by created_at (default) — both should appear
	recipes, err := ListRecipesByUser(pool, uid, 50, "created_at")
	if err != nil {
		t.Fatalf("ListRecipesByUser created_at: %v", err)
	}
	foundR1, foundR2 := false, false
	for _, rec := range recipes {
		if rec.RID == r1.RID {
			foundR1 = true
		}
		if rec.RID == r2.RID {
			foundR2 = true
		}
	}
	if !foundR1 || !foundR2 {
		t.Errorf("expected both recipes, foundR1=%v foundR2=%v", foundR1, foundR2)
	}

	// sort by times_cooked — r1 should be first (5 times cooked)
	byCooked, err := ListRecipesByUser(pool, uid, 50, "times_cooked")
	if err != nil {
		t.Fatalf("ListRecipesByUser times_cooked: %v", err)
	}
	found := false
	for _, rec := range byCooked {
		if rec.RID == r1.RID {
			found = true
			break
		}
	}
	if !found {
		t.Error("r1 not found in times_cooked sorted list")
	}
	// r1 should appear before r2 in times_cooked sort
	idx1, idx2 := -1, -1
	for i, rec := range byCooked {
		if rec.RID == r1.RID {
			idx1 = i
		}
		if rec.RID == r2.RID {
			idx2 = i
		}
	}
	if idx1 >= 0 && idx2 >= 0 && idx1 > idx2 {
		t.Errorf("expected r1 (5x cooked) before r2 (0x cooked), got idx1=%d idx2=%d", idx1, idx2)
	}
}

func TestListRecipesWithFamilyFilter(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	// Create a family
	var fid string
	err := pool.QueryRow(context.Background(),
		`INSERT INTO family (name) VALUES ($1) RETURNING fid`,
		fmt.Sprintf("TestFamFilter_%d", time.Now().UnixNano()),
	).Scan(&fid)
	if err != nil {
		t.Fatalf("setup family: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM family WHERE fid = $1", fid)
	})

	// Add user to family
	pool.Exec(context.Background(),
		`INSERT INTO user_in_family (uid, fid) VALUES ($1, $2)`, uid, fid)

	// Recipe in family
	inFamily, err := CreateRecipe(pool, uid, "Family Recipe", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup inFamily recipe: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", inFamily.RID)
	})
	pool.Exec(context.Background(),
		`INSERT INTO recipe_family (rid, fid) VALUES ($1, $2)`, inFamily.RID, fid)

	// Recipe NOT in family
	notInFamily, err := CreateRecipe(pool, uid, "Non-Family Recipe", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup notInFamily recipe: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", notInFamily.RID)
	})

	filtered, err := ListRecipes(pool, "", nil, fid, uid)
	if err != nil {
		t.Fatalf("ListRecipes with family filter: %v", err)
	}

	foundIn, foundOut := false, false
	for _, rec := range filtered {
		if rec.RID == inFamily.RID {
			foundIn = true
		}
		if rec.RID == notInFamily.RID {
			foundOut = true
		}
	}
	if !foundIn {
		t.Error("expected family recipe to appear in filtered list")
	}
	if foundOut {
		t.Error("non-family recipe should not appear in family-filtered list")
	}
}

func TestSetRecipeSource(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Source Test", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup CreateRecipe: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})

	// A newly created recipe has no source or external_id.
	got, err := GetRecipe(pool, r.RID)
	if err != nil {
		t.Fatalf("GetRecipe: %v", err)
	}
	if got.Source != nil {
		t.Errorf("expected nil Source on new recipe, got %q", *got.Source)
	}
	if got.ExternalID != nil {
		t.Errorf("expected nil ExternalID on new recipe, got %q", *got.ExternalID)
	}

	// Setting a source round-trips; external_id stays nil.
	src := "https://example.com/recipe"
	if err := SetRecipeSource(pool, r.RID, &src); err != nil {
		t.Fatalf("SetRecipeSource: %v", err)
	}
	got, err = GetRecipe(pool, r.RID)
	if err != nil {
		t.Fatalf("GetRecipe after set: %v", err)
	}
	if got.Source == nil || *got.Source != src {
		t.Errorf("Source: got %v, want %q", got.Source, src)
	}
	if got.ExternalID != nil {
		t.Errorf("ExternalID should stay nil, got %q", *got.ExternalID)
	}

	// A blank source clears the column back to NULL.
	blank := "   "
	if err := SetRecipeSource(pool, r.RID, &blank); err != nil {
		t.Fatalf("SetRecipeSource (blank): %v", err)
	}
	got, err = GetRecipe(pool, r.RID)
	if err != nil {
		t.Fatalf("GetRecipe after clear: %v", err)
	}
	if got.Source != nil {
		t.Errorf("expected nil Source after blank set, got %q", *got.Source)
	}
}

func TestListRecipesAuthorSeesPrivate(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	r, err := CreateRecipe(pool, uid, "Private Author Test", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})

	// Author can see it
	list, err := ListRecipes(pool, "", nil, "", uid)
	if err != nil {
		t.Fatalf("ListRecipes (author): %v", err)
	}
	found := false
	for _, rec := range list {
		if rec.RID == r.RID {
			found = true
			break
		}
	}
	if !found {
		t.Error("author should see their own private recipe")
	}

	// Anonymous cannot see it
	anonList, err := ListRecipes(pool, "", nil, "", "")
	if err != nil {
		t.Fatalf("ListRecipes (anon): %v", err)
	}
	for _, rec := range anonList {
		if rec.RID == r.RID {
			t.Error("anonymous should not see private recipe")
		}
	}
}

// The feed renders the author handle and an ingredient summary straight from
// the list response, so ListRecipes must fill both (it used to return
// author_username "" and ingredients null).
func TestListRecipesIncludesAuthorAndIngredients(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	var username string
	if err := pool.QueryRow(context.Background(), "SELECT username FROM users WHERE uid = $1", uid).Scan(&username); err != nil {
		t.Fatalf("setup username: %v", err)
	}

	r, err := CreateRecipe(pool, uid, "List Fields Dish", singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})

	names := []string{"listfieldsflour", "listfieldsegg"}
	for pos, name := range names {
		var iid string
		err := pool.QueryRow(context.Background(),
			`INSERT INTO ingredient (name) VALUES ($1) ON CONFLICT (name) DO UPDATE SET name=EXCLUDED.name RETURNING iid`,
			name,
		).Scan(&iid)
		if err != nil {
			t.Fatalf("setup ingredient: %v", err)
		}
		if err := AddIngredientToRecipe(pool, r.RID, iid, float64(pos+1), "cup", "", pos); err != nil {
			t.Fatalf("AddIngredientToRecipe: %v", err)
		}
	}

	for _, ings := range [][]string{nil, {"listfieldsegg"}} {
		list, err := ListRecipes(pool, "List Fields", ings, "", uid)
		if err != nil {
			t.Fatalf("ListRecipes(%v): %v", ings, err)
		}
		var got *models.Recipe
		for i := range list {
			if list[i].RID == r.RID {
				got = &list[i]
			}
		}
		if got == nil {
			t.Fatalf("ListRecipes(%v): recipe not found", ings)
		}
		if got.AuthorUsername != username {
			t.Errorf("ListRecipes(%v): author_username = %q, want %q", ings, got.AuthorUsername, username)
		}
		if len(got.Ingredients) != len(names) {
			t.Fatalf("ListRecipes(%v): got %d ingredients, want %d", ings, len(got.Ingredients), len(names))
		}
		for i, ing := range got.Ingredients {
			if ing.Name != names[i] {
				t.Errorf("ListRecipes(%v): ingredient[%d] = %q, want %q (position order)", ings, i, ing.Name, names[i])
			}
		}
	}
}

// createRecipeAt creates a recipe with the given created_at (so ordering is
// deterministic) and deletes it on cleanup.
func createRecipeAt(t *testing.T, pool *pgxpool.Pool, uid, name string, createdAt time.Time) string {
	t.Helper()
	r, err := CreateRecipe(pool, uid, name, singleSection(), 0, 0, 1, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("setup CreateRecipe %q: %v", name, err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", r.RID)
	})
	if _, err := pool.Exec(context.Background(), "UPDATE recipe SET created_at = $2 WHERE rid = $1", r.RID, createdAt); err != nil {
		t.Fatalf("setup created_at: %v", err)
	}
	return r.RID
}

func publicFamilyID(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	fid, err := dbfamily.GetOrCreatePublicFamily(pool)
	if err != nil {
		t.Fatalf("GetOrCreatePublicFamily: %v", err)
	}
	return fid
}

func TestListPublicRecipesByAuthorVisibility(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)
	publicFID := publicFamilyID(t, pool)

	var familyFID string
	err := pool.QueryRow(context.Background(),
		`INSERT INTO family (name) VALUES ($1) RETURNING fid`,
		fmt.Sprintf("TestPublicByAuthor_%d", time.Now().UnixNano()),
	).Scan(&familyFID)
	if err != nil {
		t.Fatalf("setup family: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM family WHERE fid = $1", familyFID)
	})

	now := time.Now()
	publicRID := createRecipeAt(t, pool, uid, "Public By Author", now.Add(-3*time.Minute))
	createRecipeAt(t, pool, uid, "Private By Author", now.Add(-2*time.Minute))
	sharedRID := createRecipeAt(t, pool, uid, "Family By Author", now.Add(-1*time.Minute))
	if err := AddFamilyToRecipe(pool, publicRID, publicFID); err != nil {
		t.Fatalf("AddFamilyToRecipe public: %v", err)
	}
	if err := AddFamilyToRecipe(pool, sharedRID, familyFID); err != nil {
		t.Fatalf("AddFamilyToRecipe family: %v", err)
	}

	var iid string
	err = pool.QueryRow(context.Background(),
		`INSERT INTO ingredient (name) VALUES ('publicbyauthorsalt') ON CONFLICT (name) DO UPDATE SET name=EXCLUDED.name RETURNING iid`,
	).Scan(&iid)
	if err != nil {
		t.Fatalf("setup ingredient: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe_ingredient WHERE iid = $1", iid)
		pool.Exec(context.Background(), "DELETE FROM ingredient WHERE iid = $1", iid)
	})
	if err := AddIngredientToRecipe(pool, publicRID, iid, 1, "tsp", "", 0); err != nil {
		t.Fatalf("AddIngredientToRecipe: %v", err)
	}

	recipes, total, err := ListPublicRecipesByAuthor(pool, uid, 0, 50)
	if err != nil {
		t.Fatalf("ListPublicRecipesByAuthor: %v", err)
	}
	if total != 1 {
		t.Errorf("total = %d, want 1", total)
	}
	if len(recipes) != 1 {
		t.Fatalf("len(recipes) = %d, want 1", len(recipes))
	}
	got := recipes[0]
	if got.RID != publicRID {
		t.Errorf("RID = %q, want the public recipe %q", got.RID, publicRID)
	}
	if !got.IsPublic {
		t.Error("IsPublic = false, want true")
	}
	if got.AuthorUID != uid || got.AuthorUsername == "" {
		t.Errorf("author = (%q, %q), want uid %q and a username", got.AuthorUID, got.AuthorUsername, uid)
	}
	if len(got.Ingredients) != 1 || got.Ingredients[0].Name != "publicbyauthorsalt" {
		t.Errorf("Ingredients = %+v, want [publicbyauthorsalt]", got.Ingredients)
	}
}

func TestListPublicRecipesByAuthorPaging(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)
	publicFID := publicFamilyID(t, pool)

	now := time.Now()
	var rids []string // newest first
	for i := 0; i < 3; i++ {
		rid := createRecipeAt(t, pool, uid, fmt.Sprintf("Paged Public %d", i), now.Add(-time.Duration(i)*time.Minute))
		if err := AddFamilyToRecipe(pool, rid, publicFID); err != nil {
			t.Fatalf("AddFamilyToRecipe: %v", err)
		}
		rids = append(rids, rid)
	}

	page1, total, err := ListPublicRecipesByAuthor(pool, uid, 0, 2)
	if err != nil {
		t.Fatalf("page 1: %v", err)
	}
	if total != 3 {
		t.Errorf("page 1 total = %d, want 3", total)
	}
	if len(page1) != 2 || page1[0].RID != rids[0] || page1[1].RID != rids[1] {
		t.Errorf("page 1 = %v, want the two newest %v", recipeIDs(page1), rids[:2])
	}

	page2, total, err := ListPublicRecipesByAuthor(pool, uid, 2, 2)
	if err != nil {
		t.Fatalf("page 2: %v", err)
	}
	if total != 3 {
		t.Errorf("page 2 total = %d, want 3", total)
	}
	if len(page2) != 1 || page2[0].RID != rids[2] {
		t.Errorf("page 2 = %v, want the oldest [%s]", recipeIDs(page2), rids[2])
	}
}

func recipeIDs(recipes []models.Recipe) []string {
	ids := make([]string, len(recipes))
	for i, r := range recipes {
		ids[i] = r.RID
	}
	return ids
}
