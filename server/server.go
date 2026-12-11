package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/golang-jwt/jwt/v5"
	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"
)

type contextKey string

const (
	ctxUID      contextKey = "uid"
	ctxUsername contextKey = "username"
)

var conn *pgxpool.Pool
var jwtSecret string
var placeholderStorySID string
var resendAPIKey string
var frontendBaseURL string

func Start(dbConn *pgxpool.Pool, port string, placeholderSID string) error {
	conn = dbConn
	placeholderStorySID = placeholderSID
	// Required: admin access is decided from the token's uid, so a guessable
	// secret would let anyone forge an admin token.
	jwtSecret = os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return fmt.Errorf("JWT_SECRET environment variable is required")
	}
	resendAPIKey = os.Getenv("RESEND_API_KEY")
	if resendAPIKey == "" {
		return fmt.Errorf("RESEND_API_KEY environment variable is required")
	}
	frontendBaseURL = os.Getenv("FRONTEND_BASE_URL")
	if frontendBaseURL == "" {
		return fmt.Errorf("FRONTEND_BASE_URL environment variable is required")
	}

	slog.Info("server started", "port", port)
	return http.ListenAndServe(":"+port, newRouter())
}

// newRouter builds the HTTP router. It relies on the package globals set by
// Start (conn, jwtSecret, ...) only at request time, so tests can construct it
// after setting just the globals their routes need.
func newRouter() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(corsMiddleware)

	// Auth routes (public)
	r.Post("/auth/register", handleRegister)
	r.Post("/auth/login", handleLogin)
	r.Get("/auth/me", jwtMiddleware(handleMe))
	r.Post("/auth/forgot-password", handleForgotPassword)
	r.Post("/auth/reset-password", handleResetPassword)

	// Recipe routes
	r.Get("/recipes", handleListRecipes)
	r.Post("/recipes", jwtMiddleware(handleCreateRecipe))
	r.Get("/recipes/{rid}", handleGetRecipe)
	r.Put("/recipes/{rid}", jwtMiddleware(handleUpdateRecipe))
	r.Delete("/recipes/{rid}", jwtMiddleware(handleDeleteRecipe))
	r.Patch("/recipes/{rid}/story", jwtMiddleware(handleAssignStory))

	// Ingredients & equipment
	r.Get("/ingredients", handleListIngredients)
	r.Get("/equipment", handleListEquipment)

	// Stories
	r.Post("/stories", jwtMiddleware(handleCreateStory))
	r.Get("/stories", handleListStories)
	r.Get("/stories/random", handleGetRandomStory)
	r.Get("/stories/{sid}", handleGetStory)
	r.Put("/stories/{sid}", jwtMiddleware(handleUpdateStory))
	r.Delete("/stories/{sid}", jwtMiddleware(handleDeleteStory))

	// Me routes
	r.Get("/me", jwtMiddleware(handleGetMe))
	r.Patch("/me", jwtMiddleware(handlePatchMe))
	r.Get("/me/stats", jwtMiddleware(handleGetMeStats))
	r.Get("/me/recipes", jwtMiddleware(handleGetMeRecipes))
	r.Get("/me/stories", jwtMiddleware(handleGetMeStories))
	r.Get("/me/families", jwtMiddleware(handleGetMeFamilies))

	// Families
	r.Get("/families", jwtMiddleware(handleListFamilies))
	r.Post("/families", jwtMiddleware(handleCreateFamily))
	r.Get("/families/{fid}/members", jwtMiddleware(handleGetFamilyMembers))
	r.Post("/families/{fid}/members", jwtMiddleware(handleAddMember))
	r.Delete("/families/{fid}/members/{uid}", jwtMiddleware(handleRemoveMember))
	r.Patch("/families/{fid}/members/{uid}", jwtMiddleware(handlePatchFamilyMember))
	r.Patch("/families/{fid}", jwtMiddleware(handlePatchFamily))
	r.Delete("/families/{fid}", jwtMiddleware(handleDeleteFamily))

	// Photos
	r.Get("/recipes/{rid}/photos", handleListPhotos)
	r.Post("/recipes/{rid}/photos", jwtMiddleware(handleUploadPhoto))
	r.Handle("/uploads/*", http.StripPrefix("/uploads/", http.FileServer(http.Dir("./uploads/"))))

	// Comments
	r.Get("/recipes/{rid}/comments/count", handleCountComments)
	r.Get("/recipes/{rid}/comments", handleListComments)
	r.Post("/recipes/{rid}/comments", jwtMiddleware(handleCreateComment))
	r.Delete("/comments/{cid}", jwtMiddleware(handleDeleteComment))
	r.Patch("/comments/{cid}/hidden", jwtMiddleware(handleSetCommentHidden))

	// User data (ratings, notes, cooked tracking)
	r.Get("/recipes/{rid}/user-data", jwtMiddleware(handleGetRecipeUserData))
	r.Put("/recipes/{rid}/user-data/rating", jwtMiddleware(handleSetRating))
	r.Put("/recipes/{rid}/user-data/notes", jwtMiddleware(handleSetNotes))
	r.Post("/recipes/{rid}/user-data/cooked", jwtMiddleware(handleIncrementCooked))

	// Public user profile, stats + comments
	r.Get("/users/{uid}", handleGetUserPublic)
	r.Get("/users/{uid}/recipes", handleListUserRecipes)
	r.Get("/users/{uid}/comments", handleGetUserComments)
	r.Get("/users/{uid}/stats", handleGetUserStats)
	r.Get("/users/{uid}/stories", handleListUserStories)

	// Import
	r.Post("/import", jwtMiddleware(handleImport))

	// Admin (read-only; non-admins get the unknown-route 404)
	// Registered for every method so a POST/PUT/DELETE gets the same 404
	// instead of chi's 405, which would reveal that the route exists.
	r.HandleFunc("/admin/metrics", adminOnly(handleAdminMetrics))
	r.HandleFunc("/admin/users", adminOnly(handleAdminUsers))
	r.HandleFunc("/admin/families", adminOnly(handleAdminFamilies))

	return r
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, PATCH, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func jwtMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if !strings.HasPrefix(authHeader, "Bearer ") {
			writeError(w, http.StatusUnauthorized, "missing or invalid authorization header")
			return
		}
		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")

		token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method")
			}
			return []byte(jwtSecret), nil
		})
		if err != nil || !token.Valid {
			writeError(w, http.StatusUnauthorized, "invalid token")
			return
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			writeError(w, http.StatusUnauthorized, "invalid claims")
			return
		}

		ctx := context.WithValue(r.Context(), ctxUID, claims["uid"])
		ctx = context.WithValue(ctx, ctxUsername, claims["username"])
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

func getUID(r *http.Request) string {
	v, _ := r.Context().Value(ctxUID).(string)
	return v
}

func getUsername(r *http.Request) string {
	v, _ := r.Context().Value(ctxUsername).(string)
	return v
}

// currentUsername returns the caller's username as stored now. The JWT's
// username claim goes stale after a rename (and the old name may since have
// been taken by someone else), so anything that records a name reads it from
// the database, falling back to the claim only if the lookup fails.
func currentUsername(r *http.Request) string {
	if name, err := dbusers.GetUsernameByUID(conn, getUID(r)); err == nil {
		return name
	}
	return getUsername(r)
}

// tryGetUID parses an optional Bearer token and returns the uid claim.
// Returns "" if the header is absent or the token is invalid.
func tryGetUID(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return ""
	}
	tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(jwtSecret), nil
	})
	if err != nil || !token.Valid {
		slog.Debug("token.claims not valid")
		return ""
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		slog.Debug("token.claims not okay")
		return ""
	}
	uid, _ := claims["uid"].(string)
	return uid
}

func issueToken(uid, username string) (string, error) {
	claims := jwt.MapClaims{
		"uid":      uid,
		"username": username,
		"exp":      time.Now().Add(72 * time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(jwtSecret))
}

func hashPassword(password, salt string) string {
	saltBytes, _ := hex.DecodeString(salt)
	hash := argon2.IDKey([]byte(password), saltBytes, 1, 64*1024, 4, 32)
	return hex.EncodeToString(hash)
}

func generateSalt() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	slog.Error(msg)
	writeJSON(w, status, map[string]string{"error": msg})
}

// requireOwner writes a 403 and returns false when ownerUID != requestUID.
func requireOwner(w http.ResponseWriter, ownerUID, requestUID string) bool {
	if ownerUID != requestUID {
		writeError(w, http.StatusForbidden, "forbidden")
		return false
	}
	return true
}

// coalesceSlice returns an empty slice instead of nil so JSON encodes as [].
func coalesceSlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
