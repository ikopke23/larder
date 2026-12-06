package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	dbfamily "github.com/ikopke23/larder/db/family"
	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/jackc/pgx/v5/pgconn"
)

func handleListFamilies(w http.ResponseWriter, r *http.Request) {
	uid := getUID(r)
	families, err := dbfamily.ListFamilies(conn, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list families")
		return
	}
	writeJSON(w, http.StatusOK, coalesceSlice(families))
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
	if err := dbfamily.AddMemberWithRole(conn, f.FID, uid, "admin"); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to add creator as admin")
		return
	}
	writeJSON(w, http.StatusCreated, f)
}

func handleAddMember(w http.ResponseWriter, r *http.Request) {
	fid := chi.URLParam(r, "fid")
	callerUID := getUID(r)
	callerRole, err := dbfamily.GetMemberRole(conn, fid, callerUID)
	if err != nil || callerRole != "admin" {
		writeError(w, http.StatusForbidden, "only admins can add members")
		return
	}
	var body struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	user, err := dbusers.GetUserByUsername(conn, strings.TrimSpace(body.Username))
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err := dbfamily.AddMemberWithRole(conn, fid, user.UID, "member"); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeError(w, http.StatusConflict, "user is already a member")
		} else {
			writeError(w, http.StatusInternalServerError, "failed to add member")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	fid := chi.URLParam(r, "fid")
	callerUID := getUID(r)
	targetUID := chi.URLParam(r, "uid")

	callerRole, err := dbfamily.GetMemberRole(conn, fid, callerUID)
	if err != nil {
		writeError(w, http.StatusForbidden, "not a member of this family")
		return
	}

	// Allow self-remove OR admin removing other; otherwise 403
	isSelf := callerUID == targetUID
	isAdmin := callerRole == "admin"
	if !isSelf && !isAdmin {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	// Single-admin guard: if target is admin, check count
	targetRole, err := dbfamily.GetMemberRole(conn, fid, targetUID)
	if err != nil {
		writeError(w, http.StatusNotFound, "target user is not a member of this family")
		return
	}
	if targetRole == "admin" {
		count, err := dbfamily.CountAdmins(conn, fid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to check admin count")
			return
		}
		if count == 1 {
			writeError(w, http.StatusConflict, "cannot remove the last admin")
			return
		}
	}

	if err := dbfamily.RemoveMemberRecipesFromFamily(conn, fid, targetUID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to remove member recipes")
		return
	}
	if err := dbfamily.RemoveMember(conn, fid, targetUID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to remove member")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleGetFamilyMembers(w http.ResponseWriter, r *http.Request) {
	fid := chi.URLParam(r, "fid")
	if _, err := dbfamily.GetMemberRole(conn, fid, getUID(r)); err != nil {
		writeError(w, http.StatusForbidden, "not a member of this family")
		return
	}
	members, err := dbfamily.ListFamilyMembers(conn, fid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list members")
		return
	}
	writeJSON(w, http.StatusOK, coalesceSlice(members))
}

func handlePatchFamily(w http.ResponseWriter, r *http.Request) {
	fid := chi.URLParam(r, "fid")
	callerRole, err := dbfamily.GetMemberRole(conn, fid, getUID(r))
	if err != nil || callerRole != "admin" {
		writeError(w, http.StatusForbidden, "only admins can rename the family")
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	family, err := dbfamily.RenameFamily(conn, fid, body.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to rename family")
		return
	}
	writeJSON(w, http.StatusOK, family)
}

func handleDeleteFamily(w http.ResponseWriter, r *http.Request) {
	fid := chi.URLParam(r, "fid")
	callerRole, err := dbfamily.GetMemberRole(conn, fid, getUID(r))
	if err != nil || callerRole != "admin" {
		writeError(w, http.StatusForbidden, "only admins can delete the family")
		return
	}
	if err := dbfamily.DeleteFamily(conn, fid); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete family")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handlePatchFamilyMember(w http.ResponseWriter, r *http.Request) {
	fid := chi.URLParam(r, "fid")
	targetUID := chi.URLParam(r, "uid")
	callerRole, err := dbfamily.GetMemberRole(conn, fid, getUID(r))
	if err != nil || callerRole != "admin" {
		writeError(w, http.StatusForbidden, "only admins can change member roles")
		return
	}
	var body struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Role != "admin" && body.Role != "member" {
		writeError(w, http.StatusBadRequest, "role must be admin or member")
		return
	}
	if body.Role == "member" {
		count, err := dbfamily.CountAdmins(conn, fid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to check admin count")
			return
		}
		if count == 1 {
			writeError(w, http.StatusConflict, "cannot demote the last admin")
			return
		}
	}
	if err := dbfamily.UpdateMemberRole(conn, fid, targetUID, body.Role); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update member role")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
