package cmd

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	_ = godotenv.Load("../.env")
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

func createTestUser(t *testing.T, pool *pgxpool.Pool, prefix string) *models.User {
	t.Helper()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	u, err := dbusers.CreateUser(pool, prefix+"_"+suffix, prefix+"_"+suffix+"@example.com", "hash", "salt")
	if err != nil {
		t.Fatalf("setup CreateUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", u.UID)
	})
	return u
}

func TestRunAdminGrantRevoke(t *testing.T) {
	pool := newPool(t)
	a := createTestUser(t, pool, "testcliadmin_a")
	b := createTestUser(t, pool, "testcliadmin_b")

	// Grant both so revoking a never trips the last-admin guard.
	for _, u := range []*models.User{a, b} {
		var out bytes.Buffer
		if err := runAdminGrant(pool, &out, u.Username); err != nil {
			t.Fatalf("runAdminGrant %s: %v", u.Username, err)
		}
		if want := "granted admin to " + u.Username + "\n"; out.String() != want {
			t.Errorf("grant output: got %q, want %q", out.String(), want)
		}
	}

	var out bytes.Buffer
	if err := runAdminGrant(pool, &out, a.Username); err != nil {
		t.Fatalf("runAdminGrant (again): %v", err)
	}
	if want := a.Username + " is already an admin\n"; out.String() != want {
		t.Errorf("no-op grant output: got %q, want %q", out.String(), want)
	}

	out.Reset()
	if err := runAdminList(pool, &out); err != nil {
		t.Fatalf("runAdminList: %v", err)
	}
	wantLine := a.Username + "\t" + a.CreatedAt.Format("2006-01-02") + "\n"
	if !strings.Contains(out.String(), wantLine) {
		t.Errorf("list output %q does not contain %q", out.String(), wantLine)
	}

	out.Reset()
	if err := runAdminRevoke(pool, &out, a.Username); err != nil {
		t.Fatalf("runAdminRevoke: %v", err)
	}
	if want := "revoked admin from " + a.Username + "\n"; out.String() != want {
		t.Errorf("revoke output: got %q, want %q", out.String(), want)
	}

	out.Reset()
	if err := runAdminRevoke(pool, &out, a.Username); err != nil {
		t.Fatalf("runAdminRevoke (again): %v", err)
	}
	if want := a.Username + " is not an admin\n"; out.String() != want {
		t.Errorf("no-op revoke output: got %q, want %q", out.String(), want)
	}

	out.Reset()
	if err := runAdminList(pool, &out); err != nil {
		t.Fatalf("runAdminList: %v", err)
	}
	if strings.Contains(out.String(), a.Username+"\t") {
		t.Errorf("revoked user %s still listed: %q", a.Username, out.String())
	}
}

func TestRunAdminUnknownUser(t *testing.T) {
	pool := newPool(t)
	username := fmt.Sprintf("nosuchuser_%d", time.Now().UnixNano())
	want := fmt.Sprintf("user %q not found", username)

	var out bytes.Buffer
	if err := runAdminGrant(pool, &out, username); err == nil || err.Error() != want {
		t.Errorf("runAdminGrant: got err %v, want %q", err, want)
	}
	if err := runAdminRevoke(pool, &out, username); err == nil || err.Error() != want {
		t.Errorf("runAdminRevoke: got err %v, want %q", err, want)
	}
	if out.Len() != 0 {
		t.Errorf("expected no output, got %q", out.String())
	}
}

func TestRunAdminGrantSystemUser(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	sys, err := dbusers.GetOrCreateSystemUser(pool, "testclisys_"+suffix, "testclisys_"+suffix+"@example.com")
	if err != nil {
		t.Fatalf("setup GetOrCreateSystemUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", sys.UID)
	})

	var out bytes.Buffer
	want := fmt.Sprintf("%q is a system account and cannot be an admin", sys.Username)
	if err := runAdminGrant(pool, &out, sys.Username); err == nil || err.Error() != want {
		t.Errorf("runAdminGrant system user: got err %v, want %q", err, want)
	}
}
