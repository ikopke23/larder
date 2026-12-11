package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	dbusers "github.com/ikopke23/larder/db/users"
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

// setupAdminServer points the package globals at the test database and serves
// the real router. The previous globals are restored on cleanup.
func setupAdminServer(t *testing.T) *httptest.Server {
	t.Helper()
	pool := newPool(t)
	prevConn, prevSecret := conn, jwtSecret
	conn, jwtSecret = pool, "test-secret"
	t.Cleanup(func() { conn, jwtSecret = prevConn, prevSecret })
	srv := httptest.NewServer(newRouter())
	t.Cleanup(srv.Close)
	return srv
}

var adminTestSeq int

// createAdminTestUser inserts a user (optionally an admin) and returns its uid,
// username and a token for it. The row is deleted on cleanup.
func createAdminTestUser(t *testing.T, isAdmin bool) (uid, username, token string) {
	t.Helper()
	adminTestSeq++
	suffix := fmt.Sprintf("%d_%d", time.Now().UnixNano(), adminTestSeq)
	username = "testsrvadmin_" + suffix
	err := conn.QueryRow(context.Background(),
		`INSERT INTO users (username, email, password_hash, password_salt, is_admin)
         VALUES ($1, $2, 'h', 's', $3) RETURNING uid`,
		username, username+"@example.com", isAdmin,
	).Scan(&uid)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		conn.Exec(context.Background(), "DELETE FROM users WHERE uid = $1", uid)
	})
	token, err = issueToken(uid, username)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	return uid, username, token
}

type capturedResponse struct {
	status int
	header http.Header
	body   string
}

func doGet(t *testing.T, srv *httptest.Server, path, token string) capturedResponse {
	t.Helper()
	return doRequest(t, srv, http.MethodGet, path, token)
}

func doRequest(t *testing.T, srv *httptest.Server, method, path, token string) capturedResponse {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	resp.Header.Del("Date")
	return capturedResponse{status: resp.StatusCode, header: resp.Header, body: string(b)}
}

func sameResponse(a, b capturedResponse) bool {
	if a.status != b.status || a.body != b.body || len(a.header) != len(b.header) {
		return false
	}
	for k := range a.header {
		if fmt.Sprint(a.header.Values(k)) != fmt.Sprint(b.header.Values(k)) {
			return false
		}
	}
	return true
}

var adminPaths = []string{"/admin/metrics", "/admin/users", "/admin/families"}

// T-C2: refused admin requests are indistinguishable from an unknown route.
func TestAdminRoutes_DeniedLooksLikeUnknownRoute(t *testing.T) {
	srv := setupAdminServer(t)
	_, _, userToken := createAdminTestUser(t, false)
	_, _, adminToken := createAdminTestUser(t, true)

	unknown := doGet(t, srv, "/definitely-not-a-route", "")
	if unknown.status != http.StatusNotFound {
		t.Fatalf("unknown route status = %d, want 404", unknown.status)
	}

	for _, path := range adminPaths {
		t.Run(path, func(t *testing.T) {
			for _, c := range []struct{ name, token string }{
				{"anonymous", ""},
				{"invalid token", "not-a-jwt"},
				{"non-admin", userToken},
			} {
				got := doGet(t, srv, path, c.token)
				if !sameResponse(got, unknown) {
					t.Errorf("%s: response = %+v, want identical to unknown route %+v", c.name, got, unknown)
				}
			}

			got := doGet(t, srv, path, adminToken)
			if got.status != http.StatusOK {
				t.Fatalf("admin status = %d, want 200 (body %q)", got.status, got.body)
			}
			if ct := got.header.Get("Content-Type"); ct != "application/json" {
				t.Errorf("admin Content-Type = %q, want application/json", ct)
			}
			var v map[string]any
			if err := json.Unmarshal([]byte(got.body), &v); err != nil {
				t.Errorf("admin body is not a JSON object: %v (%q)", err, got.body)
			}
		})
	}
}

func getMeIsAdmin(t *testing.T, srv *httptest.Server, token string) bool {
	t.Helper()
	resp := doGet(t, srv, "/me", token)
	if resp.status != http.StatusOK {
		t.Fatalf("/me status = %d, want 200 (body %q)", resp.status, resp.body)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(resp.body), &body); err != nil {
		t.Fatalf("decode /me: %v", err)
	}
	v, ok := body["is_admin"].(bool)
	if !ok {
		t.Fatalf("/me is_admin missing or not a bool: %v", body["is_admin"])
	}
	return v
}

// A correctly signed token whose uid matches no user, or is not a UUID at all
// (so the admin lookup errors), must still look like an unknown route.
func TestAdminRoutes_UnknownOrMalformedUIDLooksLikeUnknownRoute(t *testing.T) {
	srv := setupAdminServer(t)
	unknown := doGet(t, srv, "/definitely-not-a-route", "")

	for _, c := range []struct{ name, uid string }{
		{"unknown uid", "00000000-0000-4000-8000-000000000000"},
		{"non-uuid uid", "not-a-uuid"},
	} {
		token, err := issueToken(c.uid, "ghost")
		if err != nil {
			t.Fatalf("%s: issue token: %v", c.name, err)
		}
		for _, path := range adminPaths {
			got := doGet(t, srv, path, token)
			if !sameResponse(got, unknown) {
				t.Errorf("%s %s: response = %+v, want identical to unknown route %+v", c.name, path, got, unknown)
			}
		}
	}
}

// PATCH /me returns the caller's current is_admin alongside the new name.
func TestPatchMe_ReturnsIsAdmin(t *testing.T) {
	srv := setupAdminServer(t)
	_, username, token := createAdminTestUser(t, false)
	if _, err := dbusers.SetAdmin(conn, username, true); err != nil {
		t.Fatalf("SetAdmin grant: %v", err)
	}

	adminTestSeq++
	newName := fmt.Sprintf("rn_%d_%d", time.Now().UnixNano(), adminTestSeq)
	req, err := http.NewRequest(http.MethodPatch, srv.URL+"/me", strings.NewReader(`{"username":"`+newName+`"}`))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PATCH /me: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("PATCH /me status = %d, want 200 (body %q)", resp.StatusCode, b)
	}
	var body struct {
		Username string `json:"username"`
		IsAdmin  *bool  `json:"is_admin"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode PATCH /me: %v", err)
	}
	if body.Username != newName {
		t.Errorf("username = %q, want %q", body.Username, newName)
	}
	if body.IsAdmin == nil || !*body.IsAdmin {
		t.Errorf("is_admin = %v, want true", body.IsAdmin)
	}
}

// T-C4: admin status is read from the database on every request, so a grant
// or revoke takes effect for an already-issued token.
func TestAdmin_GrantRevokeTakesEffectImmediately(t *testing.T) {
	srv := setupAdminServer(t)
	// A second admin guarantees the revoke below is never the last admin.
	createAdminTestUser(t, true)
	_, username, token := createAdminTestUser(t, false)

	if getMeIsAdmin(t, srv, token) {
		t.Fatal("/me is_admin = true before grant, want false")
	}

	if _, err := dbusers.SetAdmin(conn, username, true); err != nil {
		t.Fatalf("SetAdmin grant: %v", err)
	}
	if !getMeIsAdmin(t, srv, token) {
		t.Error("/me is_admin = false after grant, want true")
	}
	if got := doGet(t, srv, "/admin/metrics", token); got.status != http.StatusOK {
		t.Errorf("/admin/metrics after grant = %d, want 200", got.status)
	}

	if _, err := dbusers.SetAdmin(conn, username, false); err != nil {
		t.Fatalf("SetAdmin revoke: %v", err)
	}
	if getMeIsAdmin(t, srv, token) {
		t.Error("/me is_admin = true after revoke, want false")
	}
	if got := doGet(t, srv, "/admin/metrics", token); got.status != http.StatusNotFound {
		t.Errorf("/admin/metrics after revoke = %d, want 404", got.status)
	}
}

func TestAdmin_Paging(t *testing.T) {
	srv := setupAdminServer(t)
	_, _, adminToken := createAdminTestUser(t, true)

	for _, base := range []string{"/admin/users", "/admin/families"} {
		for _, q := range []string{"?page=0", "?page=-1", "?page_size=500", "?page_size=0", "?page=abc", "?page_size=1.5"} {
			if got := doGet(t, srv, base+q, adminToken); got.status != http.StatusBadRequest {
				t.Errorf("%s%s status = %d, want 400", base, q, got.status)
			}
		}

		for _, q := range []string{"?page=9999", "?page=9223372036854775807&page_size=200"} {
			got := doGet(t, srv, base+q, adminToken)
			if got.status != http.StatusOK {
				t.Fatalf("%s%s status = %d, want 200 (body %q)", base, q, got.status, got.body)
			}
			var body struct {
				Items    json.RawMessage `json:"items"`
				Total    *int            `json:"total"`
				Page     int             `json:"page"`
				PageSize int             `json:"page_size"`
			}
			if err := json.Unmarshal([]byte(got.body), &body); err != nil {
				t.Fatalf("decode %s%s: %v", base, q, err)
			}
			if string(body.Items) != "[]" {
				t.Errorf("%s%s items = %s, want []", base, q, body.Items)
			}
			if body.Total == nil || *body.Total < 1 {
				t.Errorf("%s%s total = %v, want >= 1", base, q, body.Total)
			}
		}

		got := doGet(t, srv, base, adminToken)
		var body struct {
			Items    []json.RawMessage `json:"items"`
			Page     int               `json:"page"`
			PageSize int               `json:"page_size"`
		}
		if err := json.Unmarshal([]byte(got.body), &body); err != nil {
			t.Fatalf("decode %s: %v", base, err)
		}
		if body.Page != 1 || body.PageSize != 50 {
			t.Errorf("%s defaults page=%d page_size=%d, want 1 and 50", base, body.Page, body.PageSize)
		}
	}

	// page_size is inclusive of the 200 maximum.
	if got := doGet(t, srv, "/admin/users?page_size=200", adminToken); got.status != http.StatusOK {
		t.Errorf("/admin/users?page_size=200 status = %d, want 200 (body %q)", got.status, got.body)
	}
	if got := doGet(t, srv, "/admin/users?page_size=201", adminToken); got.status != http.StatusBadRequest {
		t.Errorf("/admin/users?page_size=201 status = %d, want 400", got.status)
	}
}

func TestAdminUsers_NoSensitiveFields(t *testing.T) {
	srv := setupAdminServer(t)
	_, _, adminToken := createAdminTestUser(t, true)

	got := doGet(t, srv, "/admin/users?page_size=1", adminToken)
	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal([]byte(got.body), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Items) != 1 {
		t.Fatalf("items len = %d, want 1", len(body.Items))
	}
	for k := range body.Items[0] {
		switch k {
		case "uid", "username", "created_at", "is_admin", "is_system":
		default:
			t.Errorf("unexpected field %q in admin user row", k)
		}
	}
}

// Non-GET methods must not reveal the routes either (chi would answer 405 for
// a GET-only route). Every caller, admins included, gets the unknown-route 404.
func TestAdminRoutes_NonGetLooksLikeUnknownRoute(t *testing.T) {
	srv := setupAdminServer(t)
	_, _, userToken := createAdminTestUser(t, false)
	_, _, adminToken := createAdminTestUser(t, true)

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		unknown := doRequest(t, srv, method, "/definitely-not-a-route", "")
		for _, path := range adminPaths {
			for _, token := range []string{"", userToken, adminToken} {
				got := doRequest(t, srv, method, path, token)
				if !sameResponse(got, unknown) {
					t.Errorf("%s %s: response = %+v, want identical to unknown route %+v", method, path, got, unknown)
				}
			}
		}
	}
}
