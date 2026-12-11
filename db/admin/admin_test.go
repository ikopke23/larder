package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5"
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

// newSnapshotTx opens a REPEATABLE READ transaction that is rolled back on
// cleanup, so every row a test seeds disappears with it. The snapshot also
// hides rows committed concurrently by other test packages sharing the
// database, which keeps the delta assertions exact.
func newSnapshotTx(t *testing.T, pool *pgxpool.Pool) pgx.Tx {
	t.Helper()
	tx, err := pool.BeginTx(context.Background(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	t.Cleanup(func() { tx.Rollback(context.Background()) })
	return tx
}

var seq int

// seedUser inserts a user whose created_at is now() + offset (a Postgres
// interval such as '-3 days'). Returns the uid.
func seedUser(t *testing.T, tx pgx.Tx, offset string, isAdmin, isSystem bool) string {
	t.Helper()
	seq++
	suffix := fmt.Sprintf("%d_%d", time.Now().UnixNano(), seq)
	var uid string
	err := tx.QueryRow(context.Background(),
		`INSERT INTO users (username, email, password_hash, password_salt, is_admin, is_system, created_at)
         VALUES ($1, $2, 'h', 's', $3, $4, now() + $5::interval) RETURNING uid`,
		"testadmin_"+suffix, "testadmin_"+suffix+"@example.com", isAdmin, isSystem, offset,
	).Scan(&uid)
	if err != nil {
		t.Fatalf("seedUser: %v", err)
	}
	return uid
}

func seedRecipe(t *testing.T, tx pgx.Tx, authorUID, offset string) string {
	t.Helper()
	var rid string
	err := tx.QueryRow(context.Background(),
		`INSERT INTO recipe (author_uid, name, created_at) VALUES ($1, 'test admin recipe', now() + $2::interval) RETURNING rid`,
		authorUID, offset,
	).Scan(&rid)
	if err != nil {
		t.Fatalf("seedRecipe: %v", err)
	}
	return rid
}

func seedFamily(t *testing.T, tx pgx.Tx, offset string, isSystem bool) string {
	t.Helper()
	seq++
	var fid string
	err := tx.QueryRow(context.Background(),
		`INSERT INTO family (name, is_system, created_at) VALUES ($1, $2, now() + $3::interval) RETURNING fid`,
		fmt.Sprintf("testadminfam_%d_%d", time.Now().UnixNano(), seq), isSystem, offset,
	).Scan(&fid)
	if err != nil {
		t.Fatalf("seedFamily: %v", err)
	}
	return fid
}

func getMetrics(t *testing.T, tx pgx.Tx) *models.AdminMetrics {
	t.Helper()
	m, err := GetMetrics(tx)
	if err != nil {
		t.Fatalf("GetMetrics: %v", err)
	}
	return m
}

func checkDelta(t *testing.T, name string, before, after, want models.AdminWindowCounts) {
	t.Helper()
	got := models.AdminWindowCounts{
		Total:   after.Total - before.Total,
		Last7d:  after.Last7d - before.Last7d,
		Last30d: after.Last30d - before.Last30d,
	}
	if got != want {
		t.Errorf("%s delta = %+v, want %+v", name, got, want)
	}
}

func TestGetMetrics_Deltas(t *testing.T) {
	pool := newPool(t)
	tx := newSnapshotTx(t, pool)

	before := getMetrics(t, tx)

	u3 := seedUser(t, tx, "-3 days", false, false)
	u10 := seedUser(t, tx, "-10 days", false, false)
	u40 := seedUser(t, tx, "-40 days", false, false)
	sys := seedUser(t, tx, "-3 days", false, true)

	seedRecipe(t, tx, u3, "-3 days")
	seedRecipe(t, tx, u10, "-10 days")
	seedRecipe(t, tx, u40, "-40 days")
	seedRecipe(t, tx, sys, "-3 days")
	seedRecipe(t, tx, sys, "-3 days")
	seedRecipe(t, tx, sys, "-10 days")
	seedRecipe(t, tx, sys, "-40 days")

	seedFamily(t, tx, "-3 days", false)
	seedFamily(t, tx, "-40 days", false)
	seedFamily(t, tx, "-3 days", true)

	after := getMetrics(t, tx)

	checkDelta(t, "users", before.Users, after.Users, models.AdminWindowCounts{Total: 3, Last7d: 1, Last30d: 2})
	checkDelta(t, "user_recipes", before.UserRecipes, after.UserRecipes, models.AdminWindowCounts{Total: 3, Last7d: 1, Last30d: 2})
	checkDelta(t, "imported_recipes", before.ImportedRecipes, after.ImportedRecipes, models.AdminWindowCounts{Total: 4, Last7d: 2, Last30d: 3})
	if d := after.Families.Total - before.Families.Total; d != 2 {
		t.Errorf("families delta = %d, want 2", d)
	}
}

func TestGetMetrics_WindowBoundary(t *testing.T) {
	pool := newPool(t)
	tx := newSnapshotTx(t, pool)

	before := getMetrics(t, tx)
	in := seedUser(t, tx, "-6 days -23 hours", false, false)
	out := seedUser(t, tx, "-7 days -1 hour", false, false)
	seedRecipe(t, tx, in, "-6 days -23 hours")
	seedRecipe(t, tx, out, "-7 days -1 hour")
	after := getMetrics(t, tx)

	want := models.AdminWindowCounts{Total: 2, Last7d: 1, Last30d: 2}
	checkDelta(t, "users", before.Users, after.Users, want)
	checkDelta(t, "user_recipes", before.UserRecipes, after.UserRecipes, want)
}

// Postgres applies a sign to each interval field separately, so both fields
// need the minus: '-29 days -23 hours' is 29d23h ago, while '-29 days 23 hours'
// would be only 28d1h ago and land well inside the window.
func TestGetMetrics_WindowBoundary30d(t *testing.T) {
	pool := newPool(t)
	tx := newSnapshotTx(t, pool)

	before := getMetrics(t, tx)
	in := seedUser(t, tx, "-29 days -23 hours", false, false)
	out := seedUser(t, tx, "-30 days -1 hour", false, false)
	seedRecipe(t, tx, in, "-29 days -23 hours")
	seedRecipe(t, tx, out, "-30 days -1 hour")
	after := getMetrics(t, tx)

	want := models.AdminWindowCounts{Total: 2, Last7d: 0, Last30d: 1}
	checkDelta(t, "users", before.Users, after.Users, want)
	checkDelta(t, "user_recipes", before.UserRecipes, after.UserRecipes, want)
}

func TestGetMetrics_NoErrorNoNegatives(t *testing.T) {
	pool := newPool(t)
	m, err := GetMetrics(pool)
	if err != nil {
		t.Fatalf("GetMetrics: %v", err)
	}
	for name, v := range map[string]int{
		"users.total": m.Users.Total, "users.last_7d": m.Users.Last7d, "users.last_30d": m.Users.Last30d,
		"user_recipes.total": m.UserRecipes.Total, "user_recipes.last_7d": m.UserRecipes.Last7d,
		"user_recipes.last_30d": m.UserRecipes.Last30d, "imported_recipes.total": m.ImportedRecipes.Total,
		"imported_recipes.last_7d": m.ImportedRecipes.Last7d, "imported_recipes.last_30d": m.ImportedRecipes.Last30d,
		"families.total": m.Families.Total,
	} {
		if v < 0 {
			t.Errorf("%s = %d, want >= 0", name, v)
		}
	}
}

func TestListUsers(t *testing.T) {
	pool := newPool(t)
	tx := newSnapshotTx(t, pool)

	// Future created_at makes the seeded users the newest rows, so the first
	// page is deterministic on the shared database.
	oldest := seedUser(t, tx, "1 hour", false, false)
	middle := seedUser(t, tx, "2 hours", false, true)
	newest := seedUser(t, tx, "3 hours", true, false)

	var wantTotal int
	if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM users`).Scan(&wantTotal); err != nil {
		t.Fatalf("count users: %v", err)
	}

	page1, total, err := ListUsers(tx, 0, 2)
	if err != nil {
		t.Fatalf("ListUsers page 1: %v", err)
	}
	if total != wantTotal {
		t.Errorf("total = %d, want %d", total, wantTotal)
	}
	if len(page1) != 2 {
		t.Fatalf("page 1 len = %d, want 2", len(page1))
	}
	if page1[0].UID != newest || page1[1].UID != middle {
		t.Errorf("page 1 order = [%s %s], want [%s %s]", page1[0].UID, page1[1].UID, newest, middle)
	}
	if !page1[0].IsAdmin || page1[0].IsSystem {
		t.Errorf("newest flags = admin %v system %v, want admin true system false", page1[0].IsAdmin, page1[0].IsSystem)
	}
	if page1[1].IsAdmin || !page1[1].IsSystem {
		t.Errorf("middle flags = admin %v system %v, want admin false system true", page1[1].IsAdmin, page1[1].IsSystem)
	}
	if !strings.HasPrefix(page1[0].Username, "testadmin_") || page1[0].CreatedAt.IsZero() {
		t.Errorf("newest row not populated: %+v", page1[0])
	}

	page2, total2, err := ListUsers(tx, 2, 2)
	if err != nil {
		t.Fatalf("ListUsers page 2: %v", err)
	}
	if total2 != wantTotal {
		t.Errorf("page 2 total = %d, want %d", total2, wantTotal)
	}
	if len(page2) == 0 || page2[0].UID != oldest {
		t.Fatalf("page 2 first row = %+v, want uid %s", page2, oldest)
	}
	if page2[0].IsAdmin || page2[0].IsSystem {
		t.Errorf("oldest flags = admin %v system %v, want both false", page2[0].IsAdmin, page2[0].IsSystem)
	}

	past, _, err := ListUsers(tx, wantTotal, 2)
	if err != nil {
		t.Fatalf("ListUsers past end: %v", err)
	}
	if len(past) != 0 {
		t.Errorf("past-end page len = %d, want 0", len(past))
	}
}

func TestAdminUser_HasNoSensitiveFields(t *testing.T) {
	b, err := json.Marshal(models.AdminUser{})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := []string{"created_at", "is_admin", "is_system", "uid", "username"}
	if len(m) != len(want) {
		t.Errorf("AdminUser JSON keys = %v, want exactly %v", m, want)
	}
	for _, k := range want {
		if _, ok := m[k]; !ok {
			t.Errorf("AdminUser JSON missing %q", k)
		}
	}
	typ := reflect.TypeOf(models.AdminUser{})
	for i := 0; i < typ.NumField(); i++ {
		name := strings.ToLower(typ.Field(i).Name)
		if strings.Contains(name, "email") || strings.Contains(name, "password") {
			t.Errorf("AdminUser has sensitive field %s", typ.Field(i).Name)
		}
	}
}

func TestListFamilies(t *testing.T) {
	pool := newPool(t)
	tx := newSnapshotTx(t, pool)

	busy := seedFamily(t, tx, "1 hour", false)
	empty := seedFamily(t, tx, "2 hours", true)

	m1 := seedUser(t, tx, "0", false, false)
	m2 := seedUser(t, tx, "0", false, false)
	for _, uid := range []string{m1, m2} {
		if _, err := tx.Exec(context.Background(),
			`INSERT INTO user_in_family (uid, fid) VALUES ($1, $2)`, uid, busy); err != nil {
			t.Fatalf("add member: %v", err)
		}
	}
	for i := 0; i < 3; i++ {
		rid := seedRecipe(t, tx, m1, "0")
		if _, err := tx.Exec(context.Background(),
			`INSERT INTO recipe_family (rid, fid) VALUES ($1, $2)`, rid, busy); err != nil {
			t.Fatalf("share recipe: %v", err)
		}
	}

	var wantTotal int
	if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM family`).Scan(&wantTotal); err != nil {
		t.Fatalf("count families: %v", err)
	}

	got, total, err := ListFamilies(tx, 0, 2)
	if err != nil {
		t.Fatalf("ListFamilies: %v", err)
	}
	if total != wantTotal {
		t.Errorf("total = %d, want %d", total, wantTotal)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].FID != empty || got[1].FID != busy {
		t.Fatalf("order = [%s %s], want [%s %s]", got[0].FID, got[1].FID, empty, busy)
	}
	if !got[0].IsSystem || got[0].MemberCount != 0 || got[0].RecipeCount != 0 {
		t.Errorf("empty family = %+v, want system with 0 members and 0 recipes", got[0])
	}
	if got[1].IsSystem || got[1].MemberCount != 2 || got[1].RecipeCount != 3 {
		t.Errorf("busy family = %+v, want non-system with 2 members and 3 recipes", got[1])
	}
	if !strings.HasPrefix(got[1].Name, "testadminfam_") || got[1].CreatedAt.IsZero() {
		t.Errorf("busy family not populated: %+v", got[1])
	}
}
