package story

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

// createTestUser inserts a minimal user and registers cleanup. Returns uid.
func createTestUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var uid string
	err := pool.QueryRow(context.Background(),
		`INSERT INTO users (username, email, password_hash, password_salt)
         VALUES ($1, $2, 'h', 's') RETURNING uid`,
		"teststoryuser_"+suffix, "teststory_"+suffix+"@example.com",
	).Scan(&uid)
	if err != nil {
		t.Fatalf("createTestUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", uid)
	})
	return uid
}

func TestCreateStory(t *testing.T) {
	pool := newPool(t)
	uid := createTestUser(t, pool)

	s, err := CreateStory(pool, uid, "TestAuthor", "Test Story Title", "Once upon a time.")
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
	uid := createTestUser(t, pool)

	created, err := CreateStory(pool, uid, "TestAuthor", "Getable Story", "Body text.")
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
	uid := createTestUser(t, pool)

	s, err := CreateStory(pool, uid, "Lister", "Listable Story", "Content.")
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
