package family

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
		"testfamuser_"+suffix, "testfam_"+suffix+"@example.com",
	).Scan(&uid)
	if err != nil {
		t.Fatalf("createTestUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", uid)
	})
	return uid
}

func TestCreateFamily(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	name := "TestFamily_" + suffix

	f, err := CreateFamily(pool, name)
	if err != nil {
		t.Fatalf("CreateFamily: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM family WHERE fid = $1", f.FID)
	})

	if f.FID == "" {
		t.Error("expected non-empty FID")
	}
	if f.Name != name {
		t.Errorf("Name: got %q, want %q", f.Name, name)
	}
	if f.CreatedAt.IsZero() {
		t.Error("expected non-zero CreatedAt")
	}
}

func TestAddMemberAndListFamilies(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	uid := createTestUser(t, pool)
	f, err := CreateFamily(pool, "TestFamily_"+suffix)
	if err != nil {
		t.Fatalf("CreateFamily: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM family WHERE fid = $1", f.FID)
	})

	if err := AddMember(pool, f.FID, uid); err != nil {
		t.Fatalf("AddMember: %v", err)
	}

	families, err := ListFamilies(pool, uid)
	if err != nil {
		t.Fatalf("ListFamilies: %v", err)
	}
	found := false
	for _, fam := range families {
		if fam.FID == f.FID {
			found = true
			break
		}
	}
	if !found {
		t.Error("family not found after AddMember")
	}
}

func TestRemoveMember(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	uid := createTestUser(t, pool)
	f, err := CreateFamily(pool, "TestFamily_"+suffix)
	if err != nil {
		t.Fatalf("CreateFamily: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM family WHERE fid = $1", f.FID)
	})

	if err := AddMember(pool, f.FID, uid); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	if err := RemoveMember(pool, f.FID, uid); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}

	families, err := ListFamilies(pool, uid)
	if err != nil {
		t.Fatalf("ListFamilies: %v", err)
	}
	for _, fam := range families {
		if fam.FID == f.FID {
			t.Error("family still present after RemoveMember")
		}
	}
}

func TestGetOrCreatePublicFamily(t *testing.T) {
	pool := newPool(t)

	fid1, err := GetOrCreatePublicFamily(pool)
	if err != nil {
		t.Fatalf("GetOrCreatePublicFamily: %v", err)
	}
	if fid1 == "" {
		t.Error("expected non-empty FID")
	}

	// Idempotent: second call returns same FID
	fid2, err := GetOrCreatePublicFamily(pool)
	if err != nil {
		t.Fatalf("GetOrCreatePublicFamily (second call): %v", err)
	}
	if fid2 != fid1 {
		t.Errorf("FID changed on second call: got %q, want %q", fid2, fid1)
	}
}
