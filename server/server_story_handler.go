package server

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	dbstory "github.com/ikopke23/larder/db/story"
)

func handleCreateStory(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
		Body string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	authorUID := getUID(r)
	authorName := currentUsername(r)
	s, err := dbstory.CreateStory(conn, authorUID, authorName, body.Name, body.Body)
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
	writeJSON(w, http.StatusOK, coalesceSlice(stories))
}

func handleUpdateStory(w http.ResponseWriter, r *http.Request) {
	sid := chi.URLParam(r, "sid")
	var body struct {
		Name string `json:"name"`
		Body string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	existing, err := dbstory.GetStory(conn, sid)
	if err != nil {
		writeError(w, http.StatusNotFound, "story not found")
		return
	}
	if existing.AuthorUID != nil && !requireOwner(w, *existing.AuthorUID, getUID(r)) {
		return
	}
	authorName := currentUsername(r)
	s, err := dbstory.UpdateStory(conn, sid, body.Name, body.Body, authorName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update story")
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func handleDeleteStory(w http.ResponseWriter, r *http.Request) {
	sid := chi.URLParam(r, "sid")
	existing, err := dbstory.GetStory(conn, sid)
	if err != nil {
		writeError(w, http.StatusNotFound, "story not found")
		return
	}
	if existing.AuthorUID == nil {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	if !requireOwner(w, *existing.AuthorUID, getUID(r)) {
		return
	}
	if err := dbstory.DeleteStoryWithOrphan(conn, sid, placeholderStorySID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete story")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleGetRandomStory(w http.ResponseWriter, r *http.Request) {
	exclude := r.URL.Query().Get("exclude")
	s, err := dbstory.GetRandomStory(conn, exclude)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get random story")
		return
	}
	if s == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func handleListUserStories(w http.ResponseWriter, r *http.Request) {
	profile, ok := profileUID(w, r)
	if !ok {
		return
	}
	stories, err := dbstory.ListStoriesByUser(conn, profile.UID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list stories")
		return
	}
	writeJSON(w, http.StatusOK, coalesceSlice(stories))
}
