package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	dbfamily "github.com/ikopke23/larder/db/family"
	dbrecipe "github.com/ikopke23/larder/db/recipe"
	dbstory "github.com/ikopke23/larder/db/story"
	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgconn"
)

func handleGetMe(w http.ResponseWriter, r *http.Request) {
	uid := getUID(r)
	user, err := dbusers.GetUserByUID(conn, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user")
		return
	}
	// Re-issue the token so the client's username claim matches the new name.
	token, err := issueToken(user.UID, user.Username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"uid":        user.UID,
		"username":   user.Username,
		"created_at": user.CreatedAt,
		"is_admin":   user.IsAdmin,
		"token":      token,
	})
}

func handlePatchMe(w http.ResponseWriter, r *http.Request) {
	uid := getUID(r)
	var body struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	username, msg := validateUsername(body.Username)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	user, err := dbusers.UpdateUsername(conn, uid, username)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeError(w, http.StatusConflict, "username already taken")
		} else {
			writeError(w, http.StatusInternalServerError, "failed to update username")
		}
		return
	}
	// Re-issue the token so the client's username claim matches the new name.
	token, err := issueToken(user.UID, user.Username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"uid":        user.UID,
		"username":   user.Username,
		"created_at": user.CreatedAt,
		"is_admin":   user.IsAdmin,
		"token":      token,
	})
}

func handleGetMeStats(w http.ResponseWriter, r *http.Request) {
	uid := getUID(r)
	stats, err := dbusers.GetUserStats(conn, uid, false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get stats")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func handleGetMeRecipes(w http.ResponseWriter, r *http.Request) {
	uid := getUID(r)
	limit := 20
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if l, err := strconv.Atoi(lStr); err == nil && l > 0 {
			if l > 100 {
				l = 100
			}
			limit = l
		}
	}
	sort := r.URL.Query().Get("sort")
	if sort != "times_cooked" && sort != "created_at" {
		sort = "created_at"
	}
	recipes, err := dbrecipe.ListRecipesByUser(conn, uid, limit, sort)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list recipes")
		return
	}
	if recipes == nil {
		recipes = []models.Recipe{}
	}
	writeJSON(w, http.StatusOK, recipes)
}

func handleGetMeStories(w http.ResponseWriter, r *http.Request) {
	uid := getUID(r)
	limit := 20
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if l, err := strconv.Atoi(lStr); err == nil && l > 0 {
			if l > 100 {
				l = 100
			}
			limit = l
		}
	}
	stories, err := dbstory.ListStoriesByUserPaged(conn, uid, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list stories")
		return
	}
	if stories == nil {
		stories = []models.Story{}
	}
	writeJSON(w, http.StatusOK, stories)
}

func handleGetMeFamilies(w http.ResponseWriter, r *http.Request) {
	uid := getUID(r)
	families, err := dbfamily.ListFamiliesWithMeta(conn, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list families")
		return
	}
	if families == nil {
		families = []models.FamilyWithMeta{}
	}
	writeJSON(w, http.StatusOK, families)
}
