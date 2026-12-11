package users

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	dbfamily "github.com/ikopke23/larder/db/family"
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

	got, err := GetUserByUID(pool, user.UID)
	if err != nil {
		t.Fatalf("GetUserByUID: %v", err)
	}
	if got.IsAdmin {
		t.Error("IsAdmin: got true, want false for a new user")
	}
	if got.IsSystem {
		t.Error("IsSystem: got true, want false for a new user")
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
	if got.IsAdmin || got.IsSystem {
		t.Errorf("flags: got is_admin=%v is_system=%v, want both false", got.IsAdmin, got.IsSystem)
	}

	if _, err := pool.Exec(context.Background(),
		"UPDATE users SET is_admin = TRUE, is_system = TRUE WHERE uid = $1", created.UID); err != nil {
		t.Fatalf("set flags: %v", err)
	}
	got, err = GetUserByUID(pool, created.UID)
	if err != nil {
		t.Fatalf("GetUserByUID after setting flags: %v", err)
	}
	if !got.IsAdmin || !got.IsSystem {
		t.Errorf("flags: got is_admin=%v is_system=%v, want both true", got.IsAdmin, got.IsSystem)
	}
}

func TestGetOrCreateSystemUser(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	username := "testsysuser_" + suffix
	email := "testsys_" + suffix + "@example.com"

	created, err := GetOrCreateSystemUser(pool, username, email)
	if err != nil {
		t.Fatalf("GetOrCreateSystemUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", created.UID)
	})
	if !created.IsSystem {
		t.Error("IsSystem on created user: got false, want true")
	}
	if created.IsAdmin {
		t.Error("IsAdmin on created user: got true, want false")
	}

	got, err := GetUserByUID(pool, created.UID)
	if err != nil {
		t.Fatalf("GetUserByUID: %v", err)
	}
	if !got.IsSystem {
		t.Error("stored is_system: got false, want true")
	}

	// Re-calling on an existing system user keeps the flag set.
	again, err := GetOrCreateSystemUser(pool, username, email)
	if err != nil {
		t.Fatalf("GetOrCreateSystemUser (second call): %v", err)
	}
	if again.UID != created.UID {
		t.Errorf("UID changed on second call: got %q, want %q", again.UID, created.UID)
	}
	if !again.IsSystem {
		t.Error("IsSystem on second call: got false, want true")
	}
}

func TestGetOrCreateSystemUserMarksExistingUser(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	username := "testsysuser_" + suffix
	email := "testsys_" + suffix + "@example.com"

	// An account that predates the is_system flag.
	existing, err := CreateUser(pool, username, email, "hash", "salt")
	if err != nil {
		t.Fatalf("setup CreateUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", existing.UID)
	})

	u, err := GetOrCreateSystemUser(pool, username, email)
	if err != nil {
		t.Fatalf("GetOrCreateSystemUser: %v", err)
	}
	if u.UID != existing.UID {
		t.Errorf("UID: got %q, want %q", u.UID, existing.UID)
	}
	if !u.IsSystem {
		t.Error("IsSystem: got false, want true")
	}

	got, err := GetUserByUID(pool, existing.UID)
	if err != nil {
		t.Fatalf("GetUserByUID: %v", err)
	}
	if !got.IsSystem {
		t.Error("stored is_system: got false, want true")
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

func TestUpdateUsernameReturnsFlags(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	created, err := CreateUser(pool, "testuser_"+suffix, "test_"+suffix+"@example.com", "hash", "salt")
	if err != nil {
		t.Fatalf("setup CreateUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", created.UID)
	})

	updated, err := UpdateUsername(pool, created.UID, "flagsoff_"+suffix)
	if err != nil {
		t.Fatalf("UpdateUsername: %v", err)
	}
	if updated.IsAdmin || updated.IsSystem {
		t.Errorf("flags: got is_admin=%v is_system=%v, want both false", updated.IsAdmin, updated.IsSystem)
	}

	if _, err := pool.Exec(context.Background(),
		"UPDATE users SET is_admin = TRUE, is_system = TRUE WHERE uid = $1", created.UID); err != nil {
		t.Fatalf("set flags: %v", err)
	}
	updated, err = UpdateUsername(pool, created.UID, "flagson_"+suffix)
	if err != nil {
		t.Fatalf("UpdateUsername after setting flags: %v", err)
	}
	if !updated.IsAdmin || !updated.IsSystem {
		t.Errorf("flags: got is_admin=%v is_system=%v, want both true", updated.IsAdmin, updated.IsSystem)
	}
}

func createAdminTestUser(t *testing.T, pool *pgxpool.Pool, prefix string) *models.User {
	t.Helper()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	u, err := CreateUser(pool, prefix+"_"+suffix, prefix+"_"+suffix+"@example.com", "hash", "salt")
	if err != nil {
		t.Fatalf("setup CreateUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", u.UID)
	})
	return u
}

func isAdmin(t *testing.T, pool *pgxpool.Pool, uid string) bool {
	t.Helper()
	u, err := GetUserByUID(pool, uid)
	if err != nil {
		t.Fatalf("GetUserByUID: %v", err)
	}
	return u.IsAdmin
}

func TestSetAdminGrantRevoke(t *testing.T) {
	pool := newPool(t)
	a := createAdminTestUser(t, pool, "testadmin_a")
	b := createAdminTestUser(t, pool, "testadmin_b")

	// Grant both so revoking one never hits the last-admin guard.
	for _, u := range []*models.User{a, b} {
		changed, err := SetAdmin(pool, strings.ToUpper(u.Username), true)
		if err != nil {
			t.Fatalf("SetAdmin grant %s: %v", u.Username, err)
		}
		if !changed {
			t.Errorf("SetAdmin grant %s: changed = false, want true", u.Username)
		}
		if !isAdmin(t, pool, u.UID) {
			t.Errorf("%s: is_admin = false after grant", u.Username)
		}
	}

	changed, err := SetAdmin(pool, a.Username, false)
	if err != nil {
		t.Fatalf("SetAdmin revoke: %v", err)
	}
	if !changed {
		t.Error("SetAdmin revoke: changed = false, want true")
	}
	if isAdmin(t, pool, a.UID) {
		t.Error("is_admin = true after revoke")
	}
}

func TestSetAdminNoOp(t *testing.T) {
	pool := newPool(t)
	u := createAdminTestUser(t, pool, "testadmin_noop")

	changed, err := SetAdmin(pool, u.Username, false)
	if err != nil {
		t.Fatalf("SetAdmin revoke non-admin: %v", err)
	}
	if changed {
		t.Error("revoke non-admin: changed = true, want false")
	}

	if _, err := SetAdmin(pool, u.Username, true); err != nil {
		t.Fatalf("SetAdmin grant: %v", err)
	}
	changed, err = SetAdmin(pool, u.Username, true)
	if err != nil {
		t.Fatalf("SetAdmin grant existing admin: %v", err)
	}
	if changed {
		t.Error("grant existing admin: changed = true, want false")
	}
}

func TestSetAdminUnknownUser(t *testing.T) {
	pool := newPool(t)
	username := fmt.Sprintf("nosuchuser_%d", time.Now().UnixNano())
	for _, admin := range []bool{true, false} {
		_, err := SetAdmin(pool, username, admin)
		if !errors.Is(err, ErrUserNotFound) {
			t.Errorf("SetAdmin(%v): got err %v, want ErrUserNotFound", admin, err)
		}
	}
}

func TestSetAdminSystemUser(t *testing.T) {
	pool := newPool(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	sys, err := GetOrCreateSystemUser(pool, "testsysadmin_"+suffix, "testsysadmin_"+suffix+"@example.com")
	if err != nil {
		t.Fatalf("setup GetOrCreateSystemUser: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", sys.UID)
	})

	_, err = SetAdmin(pool, sys.Username, true)
	if !errors.Is(err, ErrSystemUser) {
		t.Fatalf("SetAdmin grant system user: got err %v, want ErrSystemUser", err)
	}
	if isAdmin(t, pool, sys.UID) {
		t.Error("system user became admin")
	}
}

// withOnlyAdmin runs fn inside a transaction in which u is the only admin. The
// transaction is rolled back afterwards, so the shared DB is left untouched.
func withOnlyAdmin(t *testing.T, pool *pgxpool.Pool, u *models.User, fn func(tx pgx.Tx)) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback(ctx)
	// Other test packages commit admins to the same database in parallel. An
	// EXCLUSIVE lock makes their writes to users wait until this transaction
	// rolls back, so the admin count can't change under the test (reads still
	// proceed).
	if _, err := tx.Exec(ctx, "LOCK TABLE users IN EXCLUSIVE MODE"); err != nil {
		t.Fatalf("lock users: %v", err)
	}
	if _, err := tx.Exec(ctx, "UPDATE users SET is_admin = (uid = $1) WHERE is_admin OR uid = $1", u.UID); err != nil {
		t.Fatalf("seed single admin: %v", err)
	}
	fn(tx)
}

func TestSetAdminLastAdmin(t *testing.T) {
	pool := newPool(t)
	u := createAdminTestUser(t, pool, "testadmin_last")

	withOnlyAdmin(t, pool, u, func(tx pgx.Tx) {
		_, err := SetAdminTx(tx, u.Username, false)
		if !errors.Is(err, ErrLastAdmin) {
			t.Fatalf("revoke last admin: got err %v, want ErrLastAdmin", err)
		}
		var stillAdmin bool
		if err := tx.QueryRow(context.Background(),
			"SELECT is_admin FROM users WHERE uid = $1", u.UID).Scan(&stillAdmin); err != nil {
			t.Fatalf("read is_admin: %v", err)
		}
		if !stillAdmin {
			t.Error("last admin was revoked")
		}
	})
}

func TestSetAdminRevokeWithTwoAdmins(t *testing.T) {
	pool := newPool(t)
	a := createAdminTestUser(t, pool, "testadmin_two_a")
	b := createAdminTestUser(t, pool, "testadmin_two_b")

	withOnlyAdmin(t, pool, a, func(tx pgx.Tx) {
		if _, err := SetAdminTx(tx, b.Username, true); err != nil {
			t.Fatalf("grant second admin: %v", err)
		}
		changed, err := SetAdminTx(tx, a.Username, false)
		if err != nil {
			t.Fatalf("revoke with two admins: %v", err)
		}
		if !changed {
			t.Error("revoke with two admins: changed = false, want true")
		}
		// b is now the only admin.
		if _, err := SetAdminTx(tx, b.Username, false); !errors.Is(err, ErrLastAdmin) {
			t.Errorf("revoke remaining admin: got err %v, want ErrLastAdmin", err)
		}
	})
}

func TestListAdmins(t *testing.T) {
	pool := newPool(t)
	u := createAdminTestUser(t, pool, "testadmin_list")
	other := createAdminTestUser(t, pool, "testadmin_notlisted")

	if _, err := SetAdmin(pool, u.Username, true); err != nil {
		t.Fatalf("SetAdmin: %v", err)
	}
	admins, err := ListAdmins(pool)
	if err != nil {
		t.Fatalf("ListAdmins: %v", err)
	}
	var found *models.User
	for i := range admins {
		if admins[i].UID == other.UID {
			t.Errorf("non-admin %s listed", other.Username)
		}
		if admins[i].UID == u.UID {
			found = &admins[i]
		}
		if i > 0 && admins[i-1].Username > admins[i].Username {
			t.Errorf("not ordered by username: %q before %q", admins[i-1].Username, admins[i].Username)
		}
	}
	if found == nil {
		t.Fatalf("granted user %s not in ListAdmins", u.Username)
	}
	if found.Username != u.Username {
		t.Errorf("Username: got %q, want %q", found.Username, u.Username)
	}
	if found.CreatedAt.IsZero() {
		t.Error("expected non-zero CreatedAt")
	}
}

func TestGetPublicProfile(t *testing.T) {
	pool := newPool(t)
	u := createAdminTestUser(t, pool, "testprofile")

	p, err := GetPublicProfile(pool, u.UID)
	if err != nil {
		t.Fatalf("GetPublicProfile: %v", err)
	}
	if p.UID != u.UID || p.Username != u.Username || p.IsSystem || !p.CreatedAt.Equal(u.CreatedAt) {
		t.Errorf("GetPublicProfile = %+v, want uid %q username %q created_at %v is_system false", p, u.UID, u.Username, u.CreatedAt)
	}

	if _, err := GetPublicProfile(pool, "00000000-0000-4000-8000-000000000000"); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("GetPublicProfile(unknown) err = %v, want ErrUserNotFound", err)
	}
}

// statsRecipe creates a recipe for authorUID (deleted on cleanup), optionally
// shares it with the Public family, and records times_cooked by cookUID.
func statsRecipe(t *testing.T, pool *pgxpool.Pool, authorUID, name, publicFID, cookUID string, timesCooked int) string {
	t.Helper()
	ctx := context.Background()
	var rid string
	if err := pool.QueryRow(ctx,
		`INSERT INTO recipe (author_uid, name) VALUES ($1, $2) RETURNING rid`, authorUID, name,
	).Scan(&rid); err != nil {
		t.Fatalf("setup recipe %q: %v", name, err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", rid)
	})
	if publicFID != "" {
		if _, err := pool.Exec(ctx, `INSERT INTO recipe_family (rid, fid) VALUES ($1, $2)`, rid, publicFID); err != nil {
			t.Fatalf("setup recipe_family: %v", err)
		}
	}
	if timesCooked > 0 {
		if _, err := pool.Exec(ctx,
			`INSERT INTO recipe_user (rid, uid, times_cooked) VALUES ($1, $2, $3)`, rid, cookUID, timesCooked,
		); err != nil {
			t.Fatalf("setup recipe_user: %v", err)
		}
	}
	return rid
}

func publicFamilyID(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	fid, err := dbfamily.GetOrCreatePublicFamily(pool)
	if err != nil {
		t.Fatalf("GetOrCreatePublicFamily: %v", err)
	}
	return fid
}

func TestGetUserStatsPublicOnly(t *testing.T) {
	pool := newPool(t)
	u := createAdminTestUser(t, pool, "teststats")
	publicFID := publicFamilyID(t, pool)

	publicRID := statsRecipe(t, pool, u.UID, "Stats Public", publicFID, u.UID, 2)
	privateRID := statsRecipe(t, pool, u.UID, "Stats Private", "", u.UID, 9)

	all, err := GetUserStats(pool, u.UID, false)
	if err != nil {
		t.Fatalf("GetUserStats(false): %v", err)
	}
	if all.TotalRecipes != 2 {
		t.Errorf("publicOnly=false total_recipes = %d, want 2", all.TotalRecipes)
	}
	if all.FavoriteRecipeRID == nil || *all.FavoriteRecipeRID != privateRID {
		t.Errorf("publicOnly=false favorite = %v, want the private recipe %q", all.FavoriteRecipeRID, privateRID)
	}
	if all.TotalTimesCoooked != 11 {
		t.Errorf("publicOnly=false total_times_cooked = %d, want 11", all.TotalTimesCoooked)
	}

	pub, err := GetUserStats(pool, u.UID, true)
	if err != nil {
		t.Fatalf("GetUserStats(true): %v", err)
	}
	if pub.TotalRecipes != 1 {
		t.Errorf("publicOnly=true total_recipes = %d, want 1", pub.TotalRecipes)
	}
	if pub.FavoriteRecipeRID == nil || *pub.FavoriteRecipeRID != publicRID {
		t.Errorf("publicOnly=true favorite = %v, want the public recipe %q", pub.FavoriteRecipeRID, publicRID)
	}
	if pub.FavoriteRecipeTimesCoooked == nil || *pub.FavoriteRecipeTimesCoooked != 2 {
		t.Errorf("publicOnly=true favorite times cooked = %v, want 2", pub.FavoriteRecipeTimesCoooked)
	}
	if pub.TotalTimesCoooked != 11 {
		t.Errorf("publicOnly=true total_times_cooked = %d, want 11 (own activity is unfiltered)", pub.TotalTimesCoooked)
	}
}

func TestGetUserStatsPublicOnlyNoPublicFavorite(t *testing.T) {
	pool := newPool(t)
	u := createAdminTestUser(t, pool, "teststatsnofav")
	statsRecipe(t, pool, u.UID, "Stats Only Private", "", u.UID, 3)

	pub, err := GetUserStats(pool, u.UID, true)
	if err != nil {
		t.Fatalf("GetUserStats(true): %v", err)
	}
	if pub.TotalRecipes != 0 {
		t.Errorf("total_recipes = %d, want 0", pub.TotalRecipes)
	}
	if pub.FavoriteRecipeRID != nil || pub.FavoriteRecipeName != nil {
		t.Errorf("favorite = (%v, %v), want none", pub.FavoriteRecipeRID, pub.FavoriteRecipeName)
	}
}

func TestGetUserStatsMostReviewedAuthor(t *testing.T) {
	pool := newPool(t)
	reviewer := createAdminTestUser(t, pool, "testreviewer")
	author := createAdminTestUser(t, pool, "testreviewed")

	rid := statsRecipe(t, pool, author.UID, "Reviewed Dish", "", "", 0)
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO recipe_user (rid, uid, rating) VALUES ($1, $2, 4)`, rid, reviewer.UID,
	); err != nil {
		t.Fatalf("setup rating: %v", err)
	}

	stats, err := GetUserStats(pool, reviewer.UID, false)
	if err != nil {
		t.Fatalf("GetUserStats: %v", err)
	}
	if stats.MostReviewedAuthorUID == nil || *stats.MostReviewedAuthorUID != author.UID {
		t.Errorf("most_reviewed_author_uid = %v, want %q", stats.MostReviewedAuthorUID, author.UID)
	}
	if stats.MostReviewedAuthorUsername == nil || *stats.MostReviewedAuthorUsername != author.Username {
		t.Errorf("most_reviewed_author_username = %v, want %q", stats.MostReviewedAuthorUsername, author.Username)
	}
	if stats.AvgRating == nil || *stats.AvgRating != 4 {
		t.Errorf("avg_rating = %v, want 4", stats.AvgRating)
	}
}

func TestGetUserStatsMostReviewedAuthorPublicOnly(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	reviewer := createAdminTestUser(t, pool, "testreviewerpub")
	familyAuthor := createAdminTestUser(t, pool, "testreviewedfam")
	publicAuthor := createAdminTestUser(t, pool, "testreviewedpub")
	publicFID := publicFamilyID(t, pool)

	fam, err := dbfamily.CreateFamily(pool, fmt.Sprintf("teststatsfam_%d", time.Now().UnixNano()))
	if err != nil {
		t.Fatalf("setup CreateFamily: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), "DELETE FROM family WHERE fid = $1", fam.FID)
	})

	// The reviewer rates more of familyAuthor's private-family recipes than
	// publicAuthor's public ones.
	rids := []string{
		statsRecipe(t, pool, familyAuthor.UID, "Family Dish 1", fam.FID, "", 0),
		statsRecipe(t, pool, familyAuthor.UID, "Family Dish 2", fam.FID, "", 0),
		statsRecipe(t, pool, publicAuthor.UID, "Public Dish", publicFID, "", 0),
	}
	for _, rid := range rids {
		if _, err := pool.Exec(ctx,
			`INSERT INTO recipe_user (rid, uid, rating) VALUES ($1, $2, 5)`, rid, reviewer.UID,
		); err != nil {
			t.Fatalf("setup rating: %v", err)
		}
	}

	all, err := GetUserStats(pool, reviewer.UID, false)
	if err != nil {
		t.Fatalf("GetUserStats(false): %v", err)
	}
	if all.MostReviewedAuthorUID == nil || *all.MostReviewedAuthorUID != familyAuthor.UID {
		t.Errorf("publicOnly=false most_reviewed_author_uid = %v, want %q", all.MostReviewedAuthorUID, familyAuthor.UID)
	}

	pub, err := GetUserStats(pool, reviewer.UID, true)
	if err != nil {
		t.Fatalf("GetUserStats(true): %v", err)
	}
	if pub.MostReviewedAuthorUID == nil || *pub.MostReviewedAuthorUID != publicAuthor.UID {
		t.Errorf("publicOnly=true most_reviewed_author_uid = %v, want %q", pub.MostReviewedAuthorUID, publicAuthor.UID)
	}
	if pub.MostReviewedAuthorUsername == nil || *pub.MostReviewedAuthorUsername != publicAuthor.Username {
		t.Errorf("publicOnly=true most_reviewed_author_username = %v, want %q", pub.MostReviewedAuthorUsername, publicAuthor.Username)
	}
}
