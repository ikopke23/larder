package ingredient

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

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

func TestGetOrCreateIngredient(t *testing.T) {
	pool := newPool(t)
	name := fmt.Sprintf("testsalt_%d", time.Now().UnixNano())

	ing, err := GetOrCreateIngredient(pool, name)
	if err != nil {
		t.Fatalf("GetOrCreateIngredient: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM ingredient WHERE iid = $1", ing.IID)
	})

	if ing.IID == "" {
		t.Error("expected non-empty IID")
	}
	if ing.Name != name {
		t.Errorf("Name: got %q, want %q", ing.Name, name)
	}

	// Idempotent: second call returns same IID
	ing2, err := GetOrCreateIngredient(pool, name)
	if err != nil {
		t.Fatalf("GetOrCreateIngredient (second call): %v", err)
	}
	if ing2.IID != ing.IID {
		t.Errorf("IID changed on second call: got %q, want %q", ing2.IID, ing.IID)
	}
}

func TestGetOrCreateIngredient_Lowercases(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	upperName := "TESTSALT_" + suffix

	ing, err := GetOrCreateIngredient(pool, upperName)
	if err != nil {
		t.Fatalf("GetOrCreateIngredient: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM ingredient WHERE iid = $1", ing.IID)
	})

	if ing.Name != strings.ToLower(upperName) {
		t.Errorf("expected lowercase name %q, got %q", strings.ToLower(upperName), ing.Name)
	}
}

func TestListIngredients(t *testing.T) {
	pool := newPool(t)
	name := fmt.Sprintf("testsalt_%d", time.Now().UnixNano())

	ing, err := GetOrCreateIngredient(pool, name)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM ingredient WHERE iid = $1", ing.IID)
	})

	list, err := ListIngredients(pool)
	if err != nil {
		t.Fatalf("ListIngredients: %v", err)
	}
	found := false
	for _, i := range list {
		if i.IID == ing.IID {
			found = true
			break
		}
	}
	if !found {
		t.Error("created ingredient not found in list")
	}
}
