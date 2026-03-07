package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	dbfamily "github.com/ikopke23/larder/db/family"
	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgconn"
)

func handleRegister(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Username == "" || body.Password == "" || body.Email == "" {
		writeError(w, http.StatusBadRequest, "username, email, and password required")
		return
	}

	salt, err := generateSalt()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate salt")
		return
	}
	hash := hashPassword(body.Password, salt)

	user, err := dbusers.CreateUser(conn, body.Username, body.Email, hash, salt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeError(w, http.StatusConflict, "username or email already exists")
		} else {
			writeError(w, http.StatusInternalServerError, "registration failed")
		}
		return
	}

	if publicFID, err := dbfamily.GetOrCreatePublicFamily(conn); err == nil {
		dbfamily.AddMember(conn, publicFID, user.UID)
	}

	token, err := issueToken(user.UID, user.Username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue token")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{"token": token})
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user, err := dbusers.GetUserByUsername(conn, body.Username)
	if err != nil {
		slog.Error("login: user lookup failed", "username", body.Username, "err", err)
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	hash := hashPassword(body.Password, user.PasswordSalt)
	if hash != user.PasswordHash {
		slog.Warn("login: password mismatch", "username", body.Username)
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	token, err := issueToken(user.UID, user.Username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue token")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func handleMe(w http.ResponseWriter, r *http.Request) {
	uid := getUID(r)
	user, err := dbusers.GetUserByUID(conn, uid)
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, models.UserPublic{UID: user.UID, Username: user.Username})
}
