package server

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	dbrecipeuser "github.com/ikopke23/larder/db/recipeuser"
)

func handleGetRecipeUserData(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "rid")
	uid := getUID(r)

	ru, err := dbrecipeuser.GetRecipeUser(conn, rid, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user data")
		return
	}
	writeJSON(w, http.StatusOK, ru)
}

func handleSetRating(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "rid")
	uid := getUID(r)

	var body struct {
		Rating int `json:"rating"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Rating < 1 || body.Rating > 5 {
		writeError(w, http.StatusBadRequest, "rating must be between 1 and 5")
		return
	}

	if err := dbrecipeuser.SetRating(conn, rid, uid, body.Rating); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to set rating")
		return
	}

	ru, err := dbrecipeuser.GetRecipeUser(conn, rid, uid)
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, ru)
}

func handleSetNotes(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "rid")
	uid := getUID(r)

	var body struct {
		Notes string `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if err := dbrecipeuser.SetNotes(conn, rid, uid, body.Notes); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to set notes")
		return
	}

	ru, err := dbrecipeuser.GetRecipeUser(conn, rid, uid)
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, ru)
}

func handleIncrementCooked(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "rid")
	uid := getUID(r)

	ru, err := dbrecipeuser.IncrementTimesCoooked(conn, rid, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to increment cooked count")
		return
	}
	writeJSON(w, http.StatusOK, ru)
}
