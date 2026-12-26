package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	dbfamily "github.com/ikopke23/larder/db/family"
)

// doJSON sends a request with a JSON body and the given bearer token.
func doJSON(t *testing.T, srv *httptest.Server, method, path, token string, payload any) capturedResponse {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	req, err := http.NewRequest(method, srv.URL+path, bytes.NewReader(b))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return capturedResponse{status: resp.StatusCode, header: resp.Header, body: string(body)}
}

// createTestFamily makes a named family and returns its fid. Removed on cleanup.
func createTestFamily(t *testing.T, name string) string {
	t.Helper()
	f, err := dbfamily.CreateFamily(conn, fmt.Sprintf("%s_%d", name, time.Now().UnixNano()))
	if err != nil {
		t.Fatalf("create family: %v", err)
	}
	t.Cleanup(func() {
		conn.Exec(context.Background(), "DELETE FROM family WHERE fid = $1", f.FID)
	})
	return f.FID
}

// shareRecipeWithFamily links a recipe to a family.
func shareRecipeWithFamily(t *testing.T, rid, fid string) {
	t.Helper()
	if _, err := conn.Exec(context.Background(),
		`INSERT INTO recipe_family (rid, fid) VALUES ($1, $2) ON CONFLICT DO NOTHING`, rid, fid,
	); err != nil {
		t.Fatalf("share recipe with family: %v", err)
	}
}

// A recipe shared only with a family must be readable by the author and by
// every member of that family, and invisible to anonymous callers and to
// users outside the family. The detail route is unauthenticated at the
// router, so this exercises the Authorization-header path in tryGetUID:
// a caller that omits the header is treated as anonymous and gets 404.
func TestGetRecipe_FamilyOnlyVisibility(t *testing.T) {
	srv := setupAdminServer(t)

	authorUID, _, authorToken := createAdminTestUser(t, false)
	memberUID, _, memberToken := createAdminTestUser(t, false)
	_, _, outsiderToken := createAdminTestUser(t, false)

	fid := createTestFamily(t, "visibility_test")
	if err := dbfamily.AddMember(conn, fid, authorUID); err != nil {
		t.Fatalf("add author to family: %v", err)
	}
	if err := dbfamily.AddMember(conn, fid, memberUID); err != nil {
		t.Fatalf("add member to family: %v", err)
	}

	rid := createUserTestRecipe(t, authorUID, "Family Only Stew", false, time.Now())
	shareRecipeWithFamily(t, rid, fid)

	path := "/recipes/" + rid

	cases := []struct {
		name  string
		token string
		want  int
	}{
		{"anonymous (no Authorization header)", "", http.StatusNotFound},
		{"user outside the family", outsiderToken, http.StatusNotFound},
		{"family member", memberToken, http.StatusOK},
		{"author", authorToken, http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := doGet(t, srv, path, tc.token)
			if got.status != tc.want {
				t.Fatalf("GET %s as %s = %d, want %d (body %q)", path, tc.name, got.status, tc.want, got.body)
			}
			if tc.want != http.StatusOK {
				return
			}
			var body map[string]any
			if err := json.Unmarshal([]byte(got.body), &body); err != nil {
				t.Fatalf("unmarshal body: %v (body %q)", err, got.body)
			}
			if body["rid"] != rid {
				t.Errorf("rid = %v, want %v", body["rid"], rid)
			}
			if body["is_public"] != false {
				t.Errorf("is_public = %v, want false", body["is_public"])
			}
			// The edit form repopulates its sharing checkboxes from this, and a
			// save replaces the whole list, so a missing fid here silently
			// un-shares the recipe on the next edit.
			fams, _ := body["family_ids"].([]any)
			if len(fams) != 1 || fams[0] != fid {
				t.Errorf("family_ids = %v, want [%s]", body["family_ids"], fid)
			}
		})
	}
}

// Editing a family-only recipe must not un-share it. The form rebuilds its
// payload from what GET returned and the update handler replaces the whole
// family list, so the round-trip only holds if GET reports family_ids.
func TestUpdateRecipe_RoundTripKeepsFamilySharing(t *testing.T) {
	srv := setupAdminServer(t)

	authorUID, _, authorToken := createAdminTestUser(t, false)
	_, _, outsiderToken := createAdminTestUser(t, false)

	fid := createTestFamily(t, "roundtrip_test")
	if err := dbfamily.AddMember(conn, fid, authorUID); err != nil {
		t.Fatalf("add author to family: %v", err)
	}

	rid := createUserTestRecipe(t, authorUID, "Round Trip Roast", false, time.Now())
	shareRecipeWithFamily(t, rid, fid)
	path := "/recipes/" + rid

	// What the edit form loads.
	loaded := doGet(t, srv, path, authorToken)
	if loaded.status != http.StatusOK {
		t.Fatalf("load for edit = %d, want 200 (body %q)", loaded.status, loaded.body)
	}
	var recipe map[string]any
	if err := json.Unmarshal([]byte(loaded.body), &recipe); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	// What it saves back: an unrelated field changed, sharing echoed as loaded.
	payload := map[string]any{
		"name":        "Round Trip Roast (edited)",
		"sections":    recipe["sections"],
		"prep_time":   recipe["prep_time"],
		"cook_time":   recipe["cook_time"],
		"servings":    recipe["servings"],
		"ingredients": recipe["ingredients"],
		"equipment":   recipe["equipment"],
		"family_ids":  recipe["family_ids"],
		"is_public":   recipe["is_public"],
	}
	saved := doJSON(t, srv, http.MethodPut, path, authorToken, payload)
	if saved.status != http.StatusOK {
		t.Fatalf("save = %d, want 200 (body %q)", saved.status, saved.body)
	}

	// The family still has it.
	var shared int
	if err := conn.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM recipe_family WHERE rid = $1 AND fid = $2`, rid, fid,
	).Scan(&shared); err != nil {
		t.Fatalf("count sharing: %v", err)
	}
	if shared != 1 {
		t.Errorf("recipe_family rows for the family = %d, want 1 (the edit dropped its sharing)", shared)
	}

	// And it is still private: a non-member sees 404, the author sees 200.
	if got := doGet(t, srv, path, outsiderToken); got.status != http.StatusNotFound {
		t.Errorf("non-member after edit = %d, want 404", got.status)
	}
	if got := doGet(t, srv, path, authorToken); got.status != http.StatusOK {
		t.Errorf("author after edit = %d, want 200 (body %q)", got.status, got.body)
	}
}

// The combinations the single-family round-trip test does not reach: a recipe
// in two families, and one that is Public *and* shared with a family. Public
// is a system family carried by is_public, not by family_ids, so the two must
// not cancel each other out across a save.
func TestUpdateRecipe_RoundTripKeepsSharingCombinations(t *testing.T) {
	srv := setupAdminServer(t)
	authorUID, _, authorToken := createAdminTestUser(t, false)

	fidA := createTestFamily(t, "combo_a")
	fidB := createTestFamily(t, "combo_b")
	for _, fid := range []string{fidA, fidB} {
		if err := dbfamily.AddMember(conn, fid, authorUID); err != nil {
			t.Fatalf("add author to family: %v", err)
		}
	}
	publicFID, err := dbfamily.GetOrCreatePublicFamily(conn)
	if err != nil {
		t.Fatalf("GetOrCreatePublicFamily: %v", err)
	}

	cases := []struct {
		name       string
		families   []string
		alsoPublic bool
	}{
		{"two families, not public", []string{fidA, fidB}, false},
		{"one family, also public", []string{fidA}, true},
		{"two families, also public", []string{fidA, fidB}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rid := createUserTestRecipe(t, authorUID, "Combo "+tc.name, tc.alsoPublic, time.Now())
			for _, fid := range tc.families {
				shareRecipeWithFamily(t, rid, fid)
			}
			path := "/recipes/" + rid

			loaded := doGet(t, srv, path, authorToken)
			if loaded.status != http.StatusOK {
				t.Fatalf("load = %d, want 200 (body %q)", loaded.status, loaded.body)
			}
			var recipe map[string]any
			if err := json.Unmarshal([]byte(loaded.body), &recipe); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got, want := recipe["is_public"], tc.alsoPublic; got != want {
				t.Errorf("is_public on load = %v, want %v", got, want)
			}
			// family_ids must list the user families and never Public.
			gotFams, _ := recipe["family_ids"].([]any)
			if len(gotFams) != len(tc.families) {
				t.Fatalf("family_ids on load = %v, want %d entries", recipe["family_ids"], len(tc.families))
			}
			for _, f := range gotFams {
				if f == publicFID {
					t.Errorf("family_ids contains the Public family %q; it belongs in is_public", publicFID)
				}
			}

			// Save it back the way the form does.
			payload := map[string]any{
				"name":        recipe["name"],
				"sections":    recipe["sections"],
				"prep_time":   recipe["prep_time"],
				"cook_time":   recipe["cook_time"],
				"servings":    recipe["servings"],
				"ingredients": recipe["ingredients"],
				"equipment":   recipe["equipment"],
				"family_ids":  recipe["family_ids"],
				"is_public":   recipe["is_public"],
			}
			if saved := doJSON(t, srv, http.MethodPut, path, authorToken, payload); saved.status != http.StatusOK {
				t.Fatalf("save = %d, want 200 (body %q)", saved.status, saved.body)
			}

			// Every user family survives, and Public is still exactly as it was.
			for _, fid := range tc.families {
				var n int
				conn.QueryRow(context.Background(),
					`SELECT COUNT(*) FROM recipe_family WHERE rid = $1 AND fid = $2`, rid, fid).Scan(&n)
				if n != 1 {
					t.Errorf("family %s rows after save = %d, want 1 (the edit dropped it)", fid, n)
				}
			}
			var pub int
			conn.QueryRow(context.Background(),
				`SELECT COUNT(*) FROM recipe_family WHERE rid = $1 AND fid = $2`, rid, publicFID).Scan(&pub)
			wantPub := 0
			if tc.alsoPublic {
				wantPub = 1
			}
			if pub != wantPub {
				t.Errorf("Public rows after save = %d, want %d", pub, wantPub)
			}
		})
	}
}

// Leaving a family, or being removed from one, must unshare the departing
// member's own recipes from it. handleRemoveMember calls
// RemoveMemberRecipesFromFamily before RemoveMember to make that true, and it
// is the only code path that removes membership. If that cleanup is ever
// dropped or reordered, a recipe would stay shared with a family its author is
// no longer in: the edit form only renders checkboxes for families the author
// belongs to, so such a share would be invisible there and impossible to
// remove, while the family kept its access.
func TestRemoveFromFamily_UnsharesTheMembersRecipes(t *testing.T) {
	srv := setupAdminServer(t)

	authorUID, _, authorToken := createAdminTestUser(t, false)
	keeperUID, _, keeperToken := createAdminTestUser(t, false)

	cases := []struct {
		name     string
		removeAs string // whose token performs the DELETE
	}{
		{"the author leaves the family", "author"},
		{"a family admin removes the author", "keeper"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fid := createTestFamily(t, "unshare_on_leave")
			// keeper stays behind as the family's admin.
			if err := dbfamily.AddMemberWithRole(conn, fid, keeperUID, "admin"); err != nil {
				t.Fatalf("add family admin: %v", err)
			}
			if err := dbfamily.AddMemberWithRole(conn, fid, authorUID, "member"); err != nil {
				t.Fatalf("add author: %v", err)
			}

			rid := createUserTestRecipe(t, authorUID, "Leaving Loaf", false, time.Now())
			shareRecipeWithFamily(t, rid, fid)
			path := "/recipes/" + rid

			// The family can see it while the author is a member.
			if got := doGet(t, srv, path, keeperToken); got.status != http.StatusOK {
				t.Fatalf("family member before removal = %d, want 200", got.status)
			}

			caller := authorToken
			if tc.removeAs == "keeper" {
				caller = keeperToken
			}
			got := doRequest(t, srv, http.MethodDelete, "/families/"+fid+"/members/"+authorUID, caller)
			if got.status != http.StatusNoContent {
				t.Fatalf("remove member = %d, want 204 (body %q)", got.status, got.body)
			}

			// The share is gone from the join table...
			var rows int
			if err := conn.QueryRow(context.Background(),
				`SELECT COUNT(*) FROM recipe_family WHERE rid = $1 AND fid = $2`, rid, fid,
			).Scan(&rows); err != nil {
				t.Fatalf("count sharing: %v", err)
			}
			if rows != 0 {
				t.Errorf("recipe_family rows after removal = %d, want 0: the recipe is still shared "+
					"with a family its author has left, and the edit form cannot show or remove that share", rows)
			}

			// ...so the family has lost access...
			if got := doGet(t, srv, path, keeperToken); got.status != http.StatusNotFound {
				t.Errorf("family member after removal = %d, want 404", got.status)
			}

			// ...while the author still owns it and sees no stale family.
			loaded := doGet(t, srv, path, authorToken)
			if loaded.status != http.StatusOK {
				t.Fatalf("author after removal = %d, want 200 (body %q)", loaded.status, loaded.body)
			}
			var recipe map[string]any
			if err := json.Unmarshal([]byte(loaded.body), &recipe); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if fams, _ := recipe["family_ids"].([]any); len(fams) != 0 {
				t.Errorf("family_ids after removal = %v, want empty", recipe["family_ids"])
			}
		})
	}
}
