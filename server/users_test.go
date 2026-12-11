package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	dbfamily "github.com/ikopke23/larder/db/family"
	dbusers "github.com/ikopke23/larder/db/users"
)

// createUserTestRecipe inserts a recipe for uid with the given created_at,
// optionally shared with the Public family. It is deleted on cleanup.
func createUserTestRecipe(t *testing.T, uid, name string, public bool, createdAt time.Time) string {
	t.Helper()
	ctx := context.Background()
	var rid string
	if err := conn.QueryRow(ctx,
		`INSERT INTO recipe (author_uid, name, prep_time, cook_time, servings, calories, carbs, proteins, fats, created_at)
         VALUES ($1, $2, 0, 0, 1, 0, 0, 0, 0, $3) RETURNING rid`,
		uid, name, createdAt,
	).Scan(&rid); err != nil {
		t.Fatalf("create recipe: %v", err)
	}
	t.Cleanup(func() {
		conn.Exec(context.Background(), "DELETE FROM recipe WHERE rid = $1", rid)
	})
	if public {
		fid, err := dbfamily.GetOrCreatePublicFamily(conn)
		if err != nil {
			t.Fatalf("GetOrCreatePublicFamily: %v", err)
		}
		if _, err := conn.Exec(ctx, `INSERT INTO recipe_family (rid, fid) VALUES ($1, $2)`, rid, fid); err != nil {
			t.Fatalf("share recipe publicly: %v", err)
		}
	}
	return rid
}

const unknownUID = "00000000-0000-4000-8000-000000000000"

func TestUserRoutes_BadOrUnknownUIDIs404(t *testing.T) {
	srv := setupAdminServer(t)

	for _, uid := range []string{"not-a-uuid", "1234", unknownUID} {
		for _, suffix := range []string{"", "/stats", "/recipes", "/stories", "/comments"} {
			path := "/users/" + uid + suffix
			got := doGet(t, srv, path, "")
			if got.status != http.StatusNotFound {
				t.Errorf("%s status = %d, want 404 (body %q)", path, got.status, got.body)
				continue
			}
			var body map[string]string
			if err := json.Unmarshal([]byte(got.body), &body); err != nil || body["error"] != "user not found" {
				t.Errorf("%s body = %q, want error \"user not found\"", path, got.body)
			}
		}
	}
}

func TestGetUserPublic(t *testing.T) {
	srv := setupAdminServer(t)
	uid, username, _ := createAdminTestUser(t, false)

	got := doGet(t, srv, "/users/"+uid, "")
	if got.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", got.status, got.body)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(got.body), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, ok := body["email"]; ok {
		t.Error("response has an email key")
	}
	if len(body) != 4 {
		t.Errorf("keys = %v, want exactly uid, username, created_at, is_system", body)
	}
	if body["uid"] != uid || body["username"] != username || body["is_system"] != false {
		t.Errorf("body = %v, want uid %q username %q is_system false", body, uid, username)
	}
	if s, _ := body["created_at"].(string); s == "" {
		t.Errorf("created_at = %v, want a timestamp", body["created_at"])
	}
}

func TestGetUserPublic_SystemUser(t *testing.T) {
	srv := setupAdminServer(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	sys, err := dbusers.GetOrCreateSystemUser(conn, "testsrvsys_"+suffix, "testsrvsys_"+suffix+"@example.com")
	if err != nil {
		t.Fatalf("GetOrCreateSystemUser: %v", err)
	}
	t.Cleanup(func() {
		conn.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", sys.UID)
	})

	got := doGet(t, srv, "/users/"+sys.UID, "")
	if got.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", got.status, got.body)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(got.body), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["uid"] != sys.UID || body["is_system"] != true {
		t.Errorf("body = %v, want uid %q is_system true", body, sys.UID)
	}
}

func TestGetUserStats_PublicOnly(t *testing.T) {
	srv := setupAdminServer(t)
	uid, _, token := createAdminTestUser(t, false)
	now := time.Now()
	createUserTestRecipe(t, uid, "Stats Public", true, now)
	createUserTestRecipe(t, uid, "Stats Private", false, now)

	decode := func(path, token string) int {
		t.Helper()
		got := doGet(t, srv, path, token)
		if got.status != http.StatusOK {
			t.Fatalf("%s status = %d, want 200 (body %q)", path, got.status, got.body)
		}
		var body struct {
			TotalRecipes int `json:"total_recipes"`
		}
		if err := json.Unmarshal([]byte(got.body), &body); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		return body.TotalRecipes
	}

	if n := decode("/users/"+uid+"/stats", ""); n != 1 {
		t.Errorf("/users/{uid}/stats total_recipes = %d, want 1 (public only)", n)
	}
	if n := decode("/me/stats", token); n != 2 {
		t.Errorf("/me/stats total_recipes = %d, want 2", n)
	}
}

func TestListUserRecipes(t *testing.T) {
	srv := setupAdminServer(t)
	uid, _, _ := createAdminTestUser(t, false)
	now := time.Now()
	newest := createUserTestRecipe(t, uid, "Public New", true, now)
	oldest := createUserTestRecipe(t, uid, "Public Old", true, now.Add(-time.Hour))
	createUserTestRecipe(t, uid, "Private", false, now.Add(time.Minute))

	type page struct {
		Items []struct {
			RID         string          `json:"rid"`
			IsPublic    bool            `json:"is_public"`
			Ingredients json.RawMessage `json:"ingredients"`
		} `json:"items"`
		Total    int `json:"total"`
		Page     int `json:"page"`
		PageSize int `json:"page_size"`
	}
	get := func(query string) page {
		t.Helper()
		got := doGet(t, srv, "/users/"+uid+"/recipes"+query, "")
		if got.status != http.StatusOK {
			t.Fatalf("recipes%s status = %d, want 200 (body %q)", query, got.status, got.body)
		}
		var p page
		if err := json.Unmarshal([]byte(got.body), &p); err != nil {
			t.Fatalf("decode recipes%s: %v", query, err)
		}
		return p
	}

	all := get("")
	if all.Total != 2 || all.Page != 1 || all.PageSize != 50 {
		t.Errorf("defaults total=%d page=%d page_size=%d, want 2, 1, 50", all.Total, all.Page, all.PageSize)
	}
	if len(all.Items) != 2 || all.Items[0].RID != newest || all.Items[1].RID != oldest {
		t.Fatalf("items = %+v, want public recipes [%s %s]", all.Items, newest, oldest)
	}
	for _, it := range all.Items {
		if !it.IsPublic {
			t.Errorf("item %s is_public = false, want true", it.RID)
		}
	}

	p2 := get("?page=2&page_size=1")
	if p2.Total != 2 || p2.Page != 2 || p2.PageSize != 1 || len(p2.Items) != 1 || p2.Items[0].RID != oldest {
		t.Errorf("page 2 = %+v, want only %s with total 2", p2, oldest)
	}

	got := doGet(t, srv, "/users/"+uid+"/recipes?page=3&page_size=1", "")
	var raw struct {
		Items json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal([]byte(got.body), &raw); err != nil || string(raw.Items) != "[]" {
		t.Errorf("past-the-end items = %s, want [] (body %q)", raw.Items, got.body)
	}

	for _, q := range []string{"?page=0", "?page_size=201", "?page=abc"} {
		if got := doGet(t, srv, "/users/"+uid+"/recipes"+q, ""); got.status != http.StatusBadRequest {
			t.Errorf("recipes%s status = %d, want 400", q, got.status)
		}
	}
}
