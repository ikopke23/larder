package family

import (
	"context"
	"fmt"
	"os"
	"strings"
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
	// CreateFamily lowercases the stored name.
	if want := strings.ToLower(name); f.Name != want {
		t.Errorf("Name: got %q, want %q", f.Name, want)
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

func TestGetOrCreatePublicFamilyMarksSystem(t *testing.T) {
	pool := newPool(t)

	fid, err := GetOrCreatePublicFamily(pool)
	if err != nil {
		t.Fatalf("GetOrCreatePublicFamily: %v", err)
	}

	var isSystem bool
	if err := pool.QueryRow(context.Background(),
		"SELECT is_system FROM family WHERE fid = $1", fid).Scan(&isSystem); err != nil {
		t.Fatalf("read is_system: %v", err)
	}
	if !isSystem {
		t.Error("is_system: got false, want true")
	}
}

// createTestRecipe inserts a minimal recipe and registers cleanup. Returns rid.
func createTestRecipe(t *testing.T, pool *pgxpool.Pool, uid string) string {
	t.Helper()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var rid string
	err := pool.QueryRow(context.Background(),
		`INSERT INTO recipe (author_uid, name) VALUES ($1, $2) RETURNING rid`,
		uid, "TestRecipe_"+suffix,
	).Scan(&rid)
	if err != nil {
		t.Fatalf("createTestRecipe: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", rid)
	})
	return rid
}

func TestAddMemberWithRole(t *testing.T) {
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

	if err := AddMemberWithRole(pool, f.FID, uid, "admin"); err != nil {
		t.Fatalf("AddMemberWithRole: %v", err)
	}

	role, err := GetMemberRole(pool, f.FID, uid)
	if err != nil {
		t.Fatalf("GetMemberRole: %v", err)
	}
	if role != "admin" {
		t.Errorf("expected role 'admin', got %q", role)
	}
}

func TestListFamiliesWithMeta(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	uid1 := createTestUser(t, pool)
	uid2 := createTestUser(t, pool)
	f, err := CreateFamily(pool, "TestFamily_"+suffix)
	if err != nil {
		t.Fatalf("CreateFamily: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM family WHERE fid = $1", f.FID)
	})

	if err := AddMemberWithRole(pool, f.FID, uid1, "admin"); err != nil {
		t.Fatalf("AddMemberWithRole uid1: %v", err)
	}
	if err := AddMemberWithRole(pool, f.FID, uid2, "member"); err != nil {
		t.Fatalf("AddMemberWithRole uid2: %v", err)
	}

	// Add a recipe and put it in the family
	rid := createTestRecipe(t, pool, uid1)
	_, err = pool.Exec(context.Background(),
		`INSERT INTO recipe_family (rid, fid) VALUES ($1, $2)`, rid, f.FID)
	if err != nil {
		t.Fatalf("insert recipe_family: %v", err)
	}

	metas, err := ListFamiliesWithMeta(pool, uid1)
	if err != nil {
		t.Fatalf("ListFamiliesWithMeta: %v", err)
	}

	var found *models.FamilyWithMeta
	for i := range metas {
		if metas[i].FID == f.FID {
			found = &metas[i]
			break
		}
	}
	if found == nil {
		t.Fatal("family not found in ListFamiliesWithMeta result")
	}
	if found.MemberCount != 2 {
		t.Errorf("MemberCount: got %d, want 2", found.MemberCount)
	}
	if found.RecipeCount != 1 {
		t.Errorf("RecipeCount: got %d, want 1", found.RecipeCount)
	}
	if found.MyRole != "admin" {
		t.Errorf("MyRole: got %q, want 'admin'", found.MyRole)
	}

	// Verify 'Public' family is excluded
	for _, m := range metas {
		if m.Name == "Public" {
			t.Error("'Public' family should not appear in ListFamiliesWithMeta")
		}
	}
}

func TestListFamilyMembers(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	uid1 := createTestUser(t, pool)
	uid2 := createTestUser(t, pool)
	f, err := CreateFamily(pool, "TestFamily_"+suffix)
	if err != nil {
		t.Fatalf("CreateFamily: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM family WHERE fid = $1", f.FID)
	})

	if err := AddMemberWithRole(pool, f.FID, uid1, "admin"); err != nil {
		t.Fatalf("AddMemberWithRole admin: %v", err)
	}
	if err := AddMemberWithRole(pool, f.FID, uid2, "member"); err != nil {
		t.Fatalf("AddMemberWithRole member: %v", err)
	}

	// Add a recipe from uid1 into the family
	rid := createTestRecipe(t, pool, uid1)
	_, err = pool.Exec(context.Background(),
		`INSERT INTO recipe_family (rid, fid) VALUES ($1, $2)`, rid, f.FID)
	if err != nil {
		t.Fatalf("insert recipe_family: %v", err)
	}

	members, err := ListFamilyMembers(pool, f.FID)
	if err != nil {
		t.Fatalf("ListFamilyMembers: %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("expected 2 members, got %d", len(members))
	}

	var adminMember, regularMember *models.FamilyMember
	for i := range members {
		if members[i].UID == uid1 {
			adminMember = &members[i]
		}
		if members[i].UID == uid2 {
			regularMember = &members[i]
		}
	}
	if adminMember == nil {
		t.Fatal("admin member not found")
	}
	if adminMember.Role != "admin" {
		t.Errorf("admin member role: got %q, want 'admin'", adminMember.Role)
	}
	if adminMember.RecipeCount != 1 {
		t.Errorf("admin member recipe_count: got %d, want 1", adminMember.RecipeCount)
	}
	if regularMember == nil {
		t.Fatal("regular member not found")
	}
	if regularMember.Role != "member" {
		t.Errorf("regular member role: got %q, want 'member'", regularMember.Role)
	}
	if regularMember.RecipeCount != 0 {
		t.Errorf("regular member recipe_count: got %d, want 0", regularMember.RecipeCount)
	}
}

func TestCountAdmins(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	uid1 := createTestUser(t, pool)
	uid2 := createTestUser(t, pool)
	f, err := CreateFamily(pool, "TestFamily_"+suffix)
	if err != nil {
		t.Fatalf("CreateFamily: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM family WHERE fid = $1", f.FID)
	})

	if err := AddMemberWithRole(pool, f.FID, uid1, "admin"); err != nil {
		t.Fatalf("AddMemberWithRole: %v", err)
	}

	count, err := CountAdmins(pool, f.FID)
	if err != nil {
		t.Fatalf("CountAdmins: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 admin, got %d", count)
	}

	if err := AddMemberWithRole(pool, f.FID, uid2, "admin"); err != nil {
		t.Fatalf("AddMemberWithRole uid2: %v", err)
	}

	count, err = CountAdmins(pool, f.FID)
	if err != nil {
		t.Fatalf("CountAdmins after second admin: %v", err)
	}
	if count != 2 {
		t.Errorf("expected 2 admins, got %d", count)
	}
}

func TestUpdateMemberRole(t *testing.T) {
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

	if err := AddMemberWithRole(pool, f.FID, uid, "member"); err != nil {
		t.Fatalf("AddMemberWithRole: %v", err)
	}

	// Promote to admin
	if err := UpdateMemberRole(pool, f.FID, uid, "admin"); err != nil {
		t.Fatalf("UpdateMemberRole (promote): %v", err)
	}
	role, err := GetMemberRole(pool, f.FID, uid)
	if err != nil {
		t.Fatalf("GetMemberRole after promote: %v", err)
	}
	if role != "admin" {
		t.Errorf("expected 'admin' after promote, got %q", role)
	}

	// Demote back to member
	if err := UpdateMemberRole(pool, f.FID, uid, "member"); err != nil {
		t.Fatalf("UpdateMemberRole (demote): %v", err)
	}
	role, err = GetMemberRole(pool, f.FID, uid)
	if err != nil {
		t.Fatalf("GetMemberRole after demote: %v", err)
	}
	if role != "member" {
		t.Errorf("expected 'member' after demote, got %q", role)
	}
}

func TestRemoveMemberRecipesFromFamily(t *testing.T) {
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

	if err := AddMemberWithRole(pool, f.FID, uid, "member"); err != nil {
		t.Fatalf("AddMemberWithRole: %v", err)
	}

	rid := createTestRecipe(t, pool, uid)
	_, err = pool.Exec(context.Background(),
		`INSERT INTO recipe_family (rid, fid) VALUES ($1, $2)`, rid, f.FID)
	if err != nil {
		t.Fatalf("insert recipe_family: %v", err)
	}

	if err := RemoveMemberRecipesFromFamily(pool, f.FID, uid); err != nil {
		t.Fatalf("RemoveMemberRecipesFromFamily: %v", err)
	}

	// recipe_family row should be gone
	var count int
	err = pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM recipe_family WHERE fid = $1 AND rid = $2`, f.FID, rid,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count recipe_family: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0 recipe_family rows after removal, got %d", count)
	}

	// recipe row should still exist
	err = pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM recipe WHERE rid = $1`, rid,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count recipe: %v", err)
	}
	if count != 1 {
		t.Errorf("expected recipe to still exist, got count=%d", count)
	}
}
