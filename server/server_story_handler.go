package server

import (
	"encoding/json"
	"net/http"

	dbstory "github.com/ikopke23/larder/db/story"
	"github.com/ikopke23/larder/models"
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
	uid := getUID(r)
	s, err := dbstory.CreateStory(conn, uid, body.Name, body.Body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create story")
		return
	}
	writeJSON(w, http.StatusCreated, s)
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
