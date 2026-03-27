package recipe

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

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
	list, err := ListRecipes(pool, "", "", uid)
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
	filtered, err := ListRecipes(pool, "Listable", "", uid)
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
	none, err := ListRecipes(pool, "zzz_no_match_zzz", "", uid)
	if err != nil {
		t.Fatalf("ListRecipes (no-match filter): %v", err)
	}
	for _, rec := range none {
		if rec.RID == r.RID {
			t.Error("recipe unexpectedly found with non-matching name filter")
		}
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

	updated, err := UpdateRecipe(pool, r.RID, "New Name", singleSection("step1"), 10, 30, 6)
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
	list, err := ListRecipes(pool, "", "", uid)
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
	anonList, err := ListRecipes(pool, "", "", "")
	if err != nil {
		t.Fatalf("ListRecipes (anon): %v", err)
	}
	for _, rec := range anonList {
		if rec.RID == r.RID {
			t.Error("anonymous should not see private recipe")
		}
	}
}
