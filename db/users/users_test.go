package users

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

func TestCreateUser(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	username := "testuser_" + suffix
	email := "test_" + suffix + "@example.com"

	user, err := CreateUser(pool, username, email, "hashval", "saltval")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", user.UID)
	})

	if user.UID == "" {
		t.Error("expected non-empty UID")
	}
	if user.Username != username {
		t.Errorf("Username: got %q, want %q", user.Username, username)
	}
	if user.Email != email {
		t.Errorf("Email: got %q, want %q", user.Email, email)
	}
	if user.CreatedAt.IsZero() {
		t.Error("expected non-zero CreatedAt")
	}
}

func TestGetUserByUsername(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	username := "testuser_" + suffix
	email := "test_" + suffix + "@example.com"

	created, err := CreateUser(pool, username, email, "hashval", "saltval")
	if err != nil {
		t.Fatalf("setup CreateUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", created.UID)
	})

	got, err := GetUserByUsername(pool, username)
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if got.UID != created.UID {
		t.Errorf("UID mismatch: got %q, want %q", got.UID, created.UID)
	}
	if got.PasswordHash != "hashval" {
		t.Errorf("PasswordHash: got %q, want %q", got.PasswordHash, "hashval")
	}
	if got.PasswordSalt != "saltval" {
		t.Errorf("PasswordSalt: got %q, want %q", got.PasswordSalt, "saltval")
	}
}

func TestGetUserByUID(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	username := "testuser_" + suffix
	email := "test_" + suffix + "@example.com"

	created, err := CreateUser(pool, username, email, "hash", "salt")
	if err != nil {
		t.Fatalf("setup CreateUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", created.UID)
	})

	got, err := GetUserByUID(pool, created.UID)
	if err != nil {
		t.Fatalf("GetUserByUID: %v", err)
	}
	if got.Username != username {
		t.Errorf("Username: got %q, want %q", got.Username, username)
	}
	if got.Email != email {
		t.Errorf("Email: got %q, want %q", got.Email, email)
	}
}

func TestUpdateUsername(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	username := "testuser_" + suffix
	email := "test_" + suffix + "@example.com"

	created, err := CreateUser(pool, username, email, "hash", "salt")
	if err != nil {
		t.Fatalf("setup CreateUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", created.UID)
	})

	newUsername := "updated_" + suffix
	updated, err := UpdateUsername(pool, created.UID, newUsername)
	if err != nil {
		t.Fatalf("UpdateUsername: %v", err)
	}
	if updated.Username != newUsername {
		t.Errorf("Username: got %q, want %q", updated.Username, newUsername)
	}
	if updated.UID != created.UID {
		t.Errorf("UID mismatch: got %q, want %q", updated.UID, created.UID)
	}

	// Verify conflict returns 23505-wrapped error
	suffix2 := fmt.Sprintf("%d", time.Now().UnixNano())
	other, err := CreateUser(pool, "other_"+suffix2, "other_"+suffix2+"@example.com", "hash", "salt")
	if err != nil {
		t.Fatalf("setup second user: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", other.UID)
	})

	// Try to set other user's username to the same as the first (now newUsername)
	_, err = UpdateUsername(pool, other.UID, newUsername)
	if err == nil {
		t.Fatal("expected error on duplicate username, got nil")
	}
}
