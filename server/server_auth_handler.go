package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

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
	username, msg := validateUsername(body.Username)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	// Require a real address: forgot-password looks an identifier up as an
	// email before a username, so an "email" like "alice" would shadow the
	// user named alice.
	email := strings.TrimSpace(body.Email)
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
		writeError(w, http.StatusBadRequest, "invalid email address")
		return
	}

	salt, err := generateSalt()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate salt")
		return
	}
	hash := hashPassword(body.Password, salt)

	user, err := dbusers.CreateUser(conn, username, email, hash, salt)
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

	user, err := dbusers.GetUserByUsername(conn, strings.TrimSpace(body.Username))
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

func handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Identifier string `json:"identifier"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	identifier := strings.TrimSpace(body.Identifier)
	user, err := dbusers.GetUserByEmail(conn, identifier)
	if err != nil {
		user, err = dbusers.GetUserByUsername(conn, identifier)
	}

	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{
			"message": "if an account matches, a reset link has been sent",
		})
		return
	}

	count, err := dbusers.CountActiveResetTokens(conn, user.Email)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check rate limit")
		return
	}
	if count >= 3 {
		writeError(w, http.StatusTooManyRequests, "too many reset requests, try again later")
		return
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate token")
		return
	}
	token := hex.EncodeToString(tokenBytes)

	expiresAt := time.Now().Add(time.Hour)
	if err := dbusers.CreateResetToken(conn, user.UID, token, expiresAt); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create reset token")
		return
	}

	resetURL := fmt.Sprintf("%s/reset-password?token=%s", frontendBaseURL, token)
	if err := sendPasswordResetEmail(user.Email, resetURL); err != nil {
		slog.Error("failed to send password reset email", "err", err)
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "if an account matches, a reset link has been sent",
	})
}

func handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if len(body.Password) < 8 {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}

	t, err := dbusers.GetResetToken(conn, body.Token)
	if err != nil || t.Used || time.Now().After(t.ExpiresAt) {
		writeError(w, http.StatusBadRequest, "invalid or expired token")
		return
	}

	salt, err := generateSalt()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate salt")
		return
	}
	hash := hashPassword(body.Password, salt)

	if err := dbusers.ConsumeResetToken(conn, body.Token, t.UID, hash, salt); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reset password")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "password updated"})
}
