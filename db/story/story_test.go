package story

import (
	"context"
	"os"
	"testing"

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

func TestCreateStory(t *testing.T) {
	pool := newPool(t)

	s, err := CreateStory(pool, "test-uid-1", "TestAuthor", "Test Story Title", "Once upon a time.")
	if err != nil {
		t.Fatalf("CreateStory: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM story WHERE sid = $1", s.SID)
	})

	if s.SID == "" {
		t.Error("expected non-empty SID")
	}
	if s.AuthorName != "TestAuthor" {
		t.Errorf("AuthorName: got %q, want %q", s.AuthorName, "TestAuthor")
	}
	if s.Name != "Test Story Title" {
		t.Errorf("Name: got %q, want %q", s.Name, "Test Story Title")
	}
	if s.Body != "Once upon a time." {
		t.Errorf("Body: got %q, want %q", s.Body, "Once upon a time.")
	}
	if s.CreatedAt.IsZero() {
		t.Error("expected non-zero CreatedAt")
	}
}

func TestGetStory(t *testing.T) {
	pool := newPool(t)

	created, err := CreateStory(pool, "test-uid-1", "TestAuthor", "Getable Story", "Body text.")
	if err != nil {
		t.Fatalf("setup CreateStory: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM story WHERE sid = $1", created.SID)
	})

	got, err := GetStory(pool, created.SID)
	if err != nil {
		t.Fatalf("GetStory: %v", err)
	}
	if got.SID != created.SID {
		t.Errorf("SID mismatch: got %q, want %q", got.SID, created.SID)
	}
	if got.AuthorName != "TestAuthor" {
		t.Errorf("AuthorName: got %q, want %q", got.AuthorName, "TestAuthor")
	}
}

func TestGetStory_NotFound(t *testing.T) {
	pool := newPool(t)

	_, err := GetStory(pool, "00000000-0000-0000-0000-000000000000")
	if err == nil {
		t.Fatal("expected error for non-existent story, got nil")
	}
}

func TestListStories(t *testing.T) {
	pool := newPool(t)

	s, err := CreateStory(pool, "test-uid-1", "Lister", "Listable Story", "Content.")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM story WHERE sid = $1", s.SID)
	})

	list, err := ListStories(pool)
	if err != nil {
		t.Fatalf("ListStories: %v", err)
	}
	found := false
	for _, st := range list {
		if st.SID == s.SID {
			found = true
			break
		}
	}
	if !found {
		t.Error("created story not found in list")
	}
}
