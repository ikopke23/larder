package server

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	dbstory "github.com/ikopke23/larder/db/story"
	"github.com/ikopke23/larder/models"
)

func handleCreateStory(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string `json:"name"`
		Body       string `json:"body"`
		AuthorName string `json:"author_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	authorName := body.AuthorName
	if authorName == "" {
		authorName = getUsername(r)
	}
	s, err := dbstory.CreateStory(conn, authorName, body.Name, body.Body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create story")
		return
	}
	writeJSON(w, http.StatusCreated, s)
}

func handleGetStory(w http.ResponseWriter, r *http.Request) {
	sid := chi.URLParam(r, "sid")
	s, err := dbstory.GetStory(conn, sid)
	if err != nil {
		writeError(w, http.StatusNotFound, "story not found")
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func handleListStories(w http.ResponseWriter, r *http.Request) {
	stories, err := dbstory.ListStories(conn)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list stories")
		return
	}
	if stories == nil {
		stories = []models.Story{}
	}
	writeJSON(w, http.StatusOK, stories)
}
