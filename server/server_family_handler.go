package server

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	dbfamily "github.com/ikopke23/larder/db/family"
	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/ikopke23/larder/models"
)

func handleListFamilies(w http.ResponseWriter, r *http.Request) {
	uid := getUID(r)
	families, err := dbfamily.ListFamilies(conn, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list families")
		return
	}
	if families == nil {
		families = []models.Family{}
	}
	writeJSON(w, http.StatusOK, families)
}

func handleCreateFamily(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	f, err := dbfamily.CreateFamily(conn, body.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create family")
		return
	}
	uid := getUID(r)
	dbfamily.AddMember(conn, f.FID, uid)
	writeJSON(w, http.StatusCreated, f)
}

func handleAddMember(w http.ResponseWriter, r *http.Request) {
	fid := chi.URLParam(r, "fid")
	var body struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	user, err := dbusers.GetUserByUsername(conn, body.Username)
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err := dbfamily.AddMember(conn, fid, user.UID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to add member")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	fid := chi.URLParam(r, "fid")
	uid := chi.URLParam(r, "uid")
	if err := dbfamily.RemoveMember(conn, fid, uid); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to remove member")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
