package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/ikopke23/larder/models"
)

func handleGetUserComments(w http.ResponseWriter, r *http.Request) {
	uid := chi.URLParam(r, "uid")

	comments, err := dbusers.GetUserComments(conn, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user comments")
		return
	}
	if comments == nil {
		comments = []models.CommentWithRecipe{}
	}
	writeJSON(w, http.StatusOK, comments)
}

func handleGetUserStats(w http.ResponseWriter, r *http.Request) {
	uid := chi.URLParam(r, "uid")

	stats, err := dbusers.GetUserStats(conn, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user stats")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}
