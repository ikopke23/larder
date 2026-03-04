package server

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	dbcomment "github.com/ikopke23/larder/db/comment"
	dbrecipe "github.com/ikopke23/larder/db/recipe"
	dbrecipeuser "github.com/ikopke23/larder/db/recipeuser"
	"github.com/ikopke23/larder/models"
)

func handleListComments(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "rid")
	page := 1
	if p := r.URL.Query().Get("page"); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 {
			page = n
		}
	}
	limit := 10
	offset := (page - 1) * limit

	comments, total, err := dbcomment.ListCommentsByRecipe(conn, rid, offset, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list comments")
		return
	}
	if comments == nil {
		comments = []models.Comment{}
	}

	for i := range comments {
		replies, err := dbcomment.GetReplies(conn, comments[i].CID)
		if err == nil && replies != nil {
			comments[i].Replies = replies
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"comments": comments,
		"total":    total,
		"page":     page,
	})
}

func handleCreateComment(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "rid")
	uid := getUID(r)
	var body struct {
		Body      string  `json:"body"`
		ParentCID *string `json:"parent_cid"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Body == "" {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	comment, err := dbcomment.CreateComment(conn, rid, uid, body.Body, body.ParentCID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create comment")
		return
	}

	dbrecipeuser.IncrementCommentCount(conn, rid, uid)

	writeJSON(w, http.StatusCreated, comment)
}

func handleDeleteComment(w http.ResponseWriter, r *http.Request) {
	cid := chi.URLParam(r, "cid")
	uid := getUID(r)

	comment, err := dbcomment.GetComment(conn, cid)
	if err != nil {
		writeError(w, http.StatusNotFound, "comment not found")
		return
	}
	if comment.AuthorUID != uid {
		writeError(w, http.StatusForbidden, "not the author")
		return
	}
	if err := dbcomment.DeleteComment(conn, cid); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete comment")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleCountComments(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "rid")
	total, err := dbcomment.CountComments(conn, rid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to count comments")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"total": total})
}

func handleSetCommentHidden(w http.ResponseWriter, r *http.Request) {
	cid := chi.URLParam(r, "cid")
	uid := getUID(r)

	comment, err := dbcomment.GetComment(conn, cid)
	if err != nil {
		writeError(w, http.StatusNotFound, "comment not found")
		return
	}

	recipe, err := dbrecipe.GetRecipe(conn, comment.RecipeUID)
	if err != nil {
		writeError(w, http.StatusNotFound, "recipe not found")
		return
	}
	if recipe.AuthorUID != uid {
		writeError(w, http.StatusForbidden, "not the recipe owner")
		return
	}

	var body struct {
		Hidden bool `json:"hidden"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if err := dbcomment.SetHidden(conn, cid, body.Hidden); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update comment")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
