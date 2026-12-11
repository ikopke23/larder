package server

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"

	dbadmin "github.com/ikopke23/larder/db/admin"
	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/ikopke23/larder/models"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
)

var errInvalidPaging = errors.New("invalid paging parameters")

// adminOnly lets the request through only when the caller's token is valid and
// users.is_admin is true right now (read on every request, never from the
// JWT). Every refusal gets http.NotFound, byte-identical to chi's response for
// an unknown route, so the endpoint's existence is not revealed. Admin routes
// are read-only: any method other than GET also gets the 404, even for admins.
func adminOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uid := tryGetUID(r)
		if uid == "" {
			slog.Warn("admin: access denied", "uid", "anonymous", "path", r.URL.Path, "reason", "unauthenticated")
			http.NotFound(w, r)
			return
		}
		ok, err := dbusers.IsAdmin(conn, uid)
		if err != nil {
			slog.Warn("admin: access denied", "uid", uid, "path", r.URL.Path, "reason", "lookup failed", "err", err)
			http.NotFound(w, r)
			return
		}
		if !ok {
			slog.Warn("admin: access denied", "uid", uid, "path", r.URL.Path, "reason", "not admin")
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		ctx := context.WithValue(r.Context(), ctxUID, uid)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

// parsePaging reads ?page and ?page_size, defaulting to 1 and 50. A
// non-integer, page < 1, page_size < 1 or page_size > 200 is an error.
func parsePaging(r *http.Request) (page, pageSize int, err error) {
	page, pageSize = 1, defaultPageSize
	q := r.URL.Query()
	if s := q.Get("page"); s != "" {
		page, err = strconv.Atoi(s)
		if err != nil || page < 1 {
			return 0, 0, errInvalidPaging
		}
	}
	if s := q.Get("page_size"); s != "" {
		pageSize, err = strconv.Atoi(s)
		if err != nil || pageSize < 1 || pageSize > maxPageSize {
			return 0, 0, errInvalidPaging
		}
	}
	return page, pageSize, nil
}

// pageOffset converts a 1-based page into a row offset, clamping instead of
// overflowing for absurdly large pages (which then simply return no rows).
func pageOffset(page, pageSize int) int {
	if page-1 > math.MaxInt64/pageSize {
		return math.MaxInt64
	}
	return (page - 1) * pageSize
}

func handleAdminMetrics(w http.ResponseWriter, r *http.Request) {
	m, err := dbadmin.GetMetrics(conn)
	if err != nil {
		slog.Error("admin: get metrics", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to get metrics")
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	page, pageSize, err := parsePaging(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	users, total, err := dbadmin.ListUsers(conn, pageOffset(page, pageSize), pageSize)
	if err != nil {
		slog.Error("admin: list users", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to list users")
		return
	}
	writeJSON(w, http.StatusOK, models.Page[models.AdminUser]{
		Items:    coalesceSlice(users),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

func handleAdminFamilies(w http.ResponseWriter, r *http.Request) {
	page, pageSize, err := parsePaging(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	families, total, err := dbadmin.ListFamilies(conn, pageOffset(page, pageSize), pageSize)
	if err != nil {
		slog.Error("admin: list families", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to list families")
		return
	}
	writeJSON(w, http.StatusOK, models.Page[models.AdminFamily]{
		Items:    coalesceSlice(families),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}
