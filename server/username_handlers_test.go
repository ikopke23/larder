package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// These cover the validation paths, which reject before touching the
// database, so they run without DATABASE_URL (conn is nil here).

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	return body["error"]
}

func TestHandleRegister_ValidatesInput(t *testing.T) {
	cases := []struct{ name, body, wantMsg string }{
		{"reserved username", `{"username":"admin","email":"a@b.co","password":"password1"}`, "that username is reserved"},
		{"space in username", `{"username":"bad name","email":"a@b.co","password":"password1"}`,
			"username may only contain letters, numbers and underscores, with single . or - between them"},
		{"email without at", `{"username":"alice","email":"bob","password":"password1"}`, "invalid email address"},
		{"email with display name", `{"username":"alice","email":"Bob <b@c.co>","password":"password1"}`, "invalid email address"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(tc.body))
			handleRegister(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			if got := decodeError(t, rec); got != tc.wantMsg {
				t.Errorf("error = %q, want %q", got, tc.wantMsg)
			}
		})
	}
}

func TestHandlePatchMe_ValidatesUsername(t *testing.T) {
	cases := []struct{ body, wantMsg string }{
		{`{"username":"ab"}`, "username must be 3–30 characters"},
		{`{"username":"a@b"}`, "username may only contain letters, numbers and underscores, with single . or - between them"},
		{`{"username":"the-mealdb"}`, "that username is reserved"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, "/me", strings.NewReader(tc.body))
		req = req.WithContext(context.WithValue(req.Context(), ctxUID, "00000000-0000-0000-0000-000000000000"))
		handlePatchMe(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400", tc.body, rec.Code)
		}
		if got := decodeError(t, rec); got != tc.wantMsg {
			t.Errorf("%s: error = %q, want %q", tc.body, got, tc.wantMsg)
		}
	}
}
