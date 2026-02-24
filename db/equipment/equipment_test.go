package equipment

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

func TestGetOrCreateEquipment(t *testing.T) {
	pool := newPool(t)
	name := fmt.Sprintf("testpan_%d", time.Now().UnixNano())

	eq, err := GetOrCreateEquipment(pool, name)
	if err != nil {
		t.Fatalf("GetOrCreateEquipment: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM equipment WHERE eid = $1", eq.EID)
	})

	if eq.EID == "" {
		t.Error("expected non-empty EID")
	}
	if eq.Name != name {
		t.Errorf("Name: got %q, want %q", eq.Name, name)
	}

	// Idempotent
	eq2, err := GetOrCreateEquipment(pool, name)
	if err != nil {
		t.Fatalf("GetOrCreateEquipment (second call): %v", err)
	}
	if eq2.EID != eq.EID {
		t.Errorf("EID changed on second call: got %q, want %q", eq2.EID, eq.EID)
	}
}

func TestGetOrCreateEquipment_Lowercases(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	upperName := "TESTPAN_" + suffix

	eq, err := GetOrCreateEquipment(pool, upperName)
	if err != nil {
		t.Fatalf("GetOrCreateEquipment: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM equipment WHERE eid = $1", eq.EID)
	})

	if eq.Name != strings.ToLower(upperName) {
		t.Errorf("expected lowercase %q, got %q", strings.ToLower(upperName), eq.Name)
	}
}

func TestListEquipment(t *testing.T) {
	pool := newPool(t)
	name := fmt.Sprintf("testpan_%d", time.Now().UnixNano())

	eq, err := GetOrCreateEquipment(pool, name)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM equipment WHERE eid = $1", eq.EID)
	})

	list, err := ListEquipment(pool)
	if err != nil {
		t.Fatalf("ListEquipment: %v", err)
	}
	found := false
	for _, e := range list {
		if e.EID == eq.EID {
			found = true
			break
		}
	}
	if !found {
		t.Error("created equipment not found in list")
	}
}
