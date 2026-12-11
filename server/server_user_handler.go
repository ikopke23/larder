package server

import (
	"errors"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"
	dbrecipe "github.com/ikopke23/larder/db/recipe"
	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/ikopke23/larder/models"
)

var uuidRe = regexp.MustCompile("^[0-9a-fA-F]{8}-([0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}$")

// profileUID returns the {uid} path parameter if it names an existing user.
// Otherwise it writes a 404 "user not found" (or a 500 if the lookup fails)
// and returns ok = false.
func profileUID(w http.ResponseWriter, r *http.Request) (*models.UserProfilePublic, bool) {
	uid := chi.URLParam(r, "uid")
	if !uuidRe.MatchString(uid) {
		writeError(w, http.StatusNotFound, "user not found")
		return nil, false
	}
	profile, err := dbusers.GetPublicProfile(conn, uid)
	if errors.Is(err, dbusers.ErrUserNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return nil, false
	}
	if err != nil {
		slog.Error("get public profile", "uid", uid, "err", err)
		writeError(w, http.StatusInternalServerError, "failed to get user")
		return nil, false
	}
	return profile, true
}

func handleGetUserPublic(w http.ResponseWriter, r *http.Request) {
	profile, ok := profileUID(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func handleListUserRecipes(w http.ResponseWriter, r *http.Request) {
	profile, ok := profileUID(w, r)
	if !ok {
		return
	}
	page, pageSize, err := parsePaging(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	recipes, total, err := dbrecipe.ListPublicRecipesByAuthor(conn, profile.UID, pageOffset(page, pageSize), pageSize)
	if err != nil {
		slog.Error("list user recipes", "uid", profile.UID, "err", err)
		writeError(w, http.StatusInternalServerError, "failed to list user recipes")
		return
	}
	writeJSON(w, http.StatusOK, models.Page[models.Recipe]{
		Items:    coalesceSlice(recipes),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

func handleGetUserComments(w http.ResponseWriter, r *http.Request) {
	profile, ok := profileUID(w, r)
	if !ok {
		return
	}

	comments, err := dbusers.GetUserComments(conn, profile.UID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user comments")
		return
	}
	writeJSON(w, http.StatusOK, coalesceSlice(comments))
}

func handleGetUserStats(w http.ResponseWriter, r *http.Request) {
	profile, ok := profileUID(w, r)
	if !ok {
		return
	}

	stats, err := dbusers.GetUserStats(conn, profile.UID, true)
	if err != nil {
		slog.Error("get user stats", "uid", profile.UID, "err", err)
		writeError(w, http.StatusInternalServerError, "failed to get user stats")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}
