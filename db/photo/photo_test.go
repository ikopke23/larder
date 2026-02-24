package photo

import (
	"context"
	"fmt"
	"os"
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

func createTestUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var uid string
	err := pool.QueryRow(context.Background(),
		`INSERT INTO users (username, email, password_hash, password_salt)
         VALUES ($1, $2, 'h', 's') RETURNING uid`,
		"testphotouser_"+suffix, "testphoto_"+suffix+"@example.com",
	).Scan(&uid)
	if err != nil {
		t.Fatalf("createTestUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", uid)
	})
	return uid
}

func createTestRecipe(t *testing.T, pool *pgxpool.Pool, authorUID string) string {
	t.Helper()
	var rid string
	err := pool.QueryRow(context.Background(),
		`INSERT INTO recipe (author_uid, name, steps, prep_time, cook_time, servings)
         VALUES ($1, 'Test Recipe', '{}', 0, 0, 1) RETURNING rid`,
		authorUID,
	).Scan(&rid)
	if err != nil {
		t.Fatalf("createTestRecipe: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", rid)
	})
	return rid
}

func TestAddPhoto(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)
	rid := createTestRecipe(t, pool, uid)

	p, err := AddPhoto(pool, rid, "sunset.jpg", "https://example.com/sunset.jpg")
	if err != nil {
		t.Fatalf("AddPhoto: %v", err)
	}
	// recipe_photo rows are cascade-deleted when recipe is deleted; no separate cleanup needed

	if p.PID == "" {
		t.Error("expected non-empty PID")
	}
	if p.RID != rid {
		t.Errorf("RID: got %q, want %q", p.RID, rid)
	}
	if p.Name != "sunset.jpg" {
		t.Errorf("Name: got %q, want %q", p.Name, "sunset.jpg")
	}
	if p.Link != "https://example.com/sunset.jpg" {
		t.Errorf("Link: got %q, want %q", p.Link, "https://example.com/sunset.jpg")
	}
	if p.UploadedAt.IsZero() {
		t.Error("expected non-zero UploadedAt")
	}
}

func TestListPhotosForRecipe(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)
	rid := createTestRecipe(t, pool, uid)

	p1, err := AddPhoto(pool, rid, "photo1.jpg", "https://example.com/1.jpg")
	if err != nil {
		t.Fatalf("AddPhoto 1: %v", err)
	}
	p2, err := AddPhoto(pool, rid, "photo2.jpg", "https://example.com/2.jpg")
	if err != nil {
		t.Fatalf("AddPhoto 2: %v", err)
	}

	list, err := ListPhotosForRecipe(pool, rid)
	if err != nil {
		t.Fatalf("ListPhotosForRecipe: %v", err)
	}
	if len(list) < 2 {
		t.Fatalf("expected at least 2 photos, got %d", len(list))
	}

	ids := map[string]bool{}
	for _, p := range list {
		ids[p.PID] = true
	}
	if !ids[p1.PID] {
		t.Errorf("photo1 (PID %q) not in list", p1.PID)
	}
	if !ids[p2.PID] {
		t.Errorf("photo2 (PID %q) not in list", p2.PID)
	}
}
