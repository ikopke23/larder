package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/golang-jwt/jwt/v5"
	"github.com/ikopke23/larder/db/equipment"
	dbfamily "github.com/ikopke23/larder/db/family"
	dbingredient "github.com/ikopke23/larder/db/ingredient"
	dbrecipe "github.com/ikopke23/larder/db/recipe"
	dbstory "github.com/ikopke23/larder/db/story"
	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/argon2"
)

type contextKey string

const (
	ctxUID      contextKey = "uid"
	ctxUsername contextKey = "username"
)

var conn *pgx.Conn

func Start(dbConn *pgx.Conn, port string) error {
	conn = dbConn
	r := chi.NewRouter()

	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(corsMiddleware)

	// Auth routes (public)
	r.Post("/auth/register", handleRegister)
	r.Post("/auth/login", handleLogin)
	r.Get("/auth/me", jwtMiddleware(handleMe))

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
	r.Get("/stories", jwtMiddleware(handleListStories))

	// Families
	r.Get("/families", jwtMiddleware(handleListFamilies))
	r.Post("/families", jwtMiddleware(handleCreateFamily))
	r.Post("/families/{fid}/members", jwtMiddleware(handleAddMember))
	r.Delete("/families/{fid}/members/{uid}", jwtMiddleware(handleRemoveMember))

	fmt.Printf("Larder listening on :%s\n", port)
	return http.ListenAndServe(":"+port, r)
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
		secret := os.Getenv("JWT_SECRET")
		if secret == "" {
			secret = "dev-secret"
		}

		token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method")
			}
			return []byte(secret), nil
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

func issueToken(uid, username string) (string, error) {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "dev-secret"
	}
	claims := jwt.MapClaims{
		"uid":      uid,
		"username": username,
		"exp":      time.Now().Add(72 * time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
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
	writeJSON(w, status, map[string]string{"error": msg})
}

// --- Auth handlers ---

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
		writeError(w, http.StatusConflict, "username or email already exists")
		return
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
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	hash := hashPassword(body.Password, user.PasswordSalt)
	if hash != user.PasswordHash {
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

// --- Recipe handlers ---

type recipeBody struct {
	Name        string                    `json:"name"`
	Steps       []string                  `json:"steps"`
	PrepTime    int                       `json:"prep_time"`
	CookTime    int                       `json:"cook_time"`
	Servings    int                       `json:"servings"`
	Ingredients []models.RecipeIngredient `json:"ingredients"`
	Equipment   []models.RecipeEquipment  `json:"equipment"`
}

func handleListRecipes(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	ing := r.URL.Query().Get("ingredient")
	recipes, err := dbrecipe.ListRecipes(conn, name, ing)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list recipes")
		return
	}
	if recipes == nil {
		recipes = []models.Recipe{}
	}
	writeJSON(w, http.StatusOK, recipes)
}

func handleCreateRecipe(w http.ResponseWriter, r *http.Request) {
	var body recipeBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	uid := getUID(r)
	recipe, err := dbrecipe.CreateRecipe(conn, uid, body.Name, body.Steps, body.PrepTime, body.CookTime, body.Servings)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create recipe")
		return
	}

	// Upsert ingredients
	for _, ri := range body.Ingredients {
		ing, err := dbingredient.GetOrCreateIngredient(conn, ri.Name)
		if err != nil {
			continue
		}
		dbrecipe.AddIngredientToRecipe(conn, recipe.RID, ing.IID, ri.Quantity, ri.Unit)
	}

	// Upsert equipment
	for _, re := range body.Equipment {
		eq, err := equipment.GetOrCreateEquipment(conn, re.Name)
		if err != nil {
			continue
		}
		dbrecipe.AddEquipmentToRecipe(conn, recipe.RID, eq.EID)
	}

	// Reload with ingredients/equipment
	full, err := dbrecipe.GetRecipe(conn, recipe.RID)
	if err != nil {
		writeJSON(w, http.StatusCreated, recipe)
		return
	}
	writeJSON(w, http.StatusCreated, full)
}

func handleGetRecipe(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "rid")
	recipe, err := dbrecipe.GetRecipe(conn, rid)
	if err != nil {
		writeError(w, http.StatusNotFound, "recipe not found")
		return
	}
	writeJSON(w, http.StatusOK, recipe)
}

func handleUpdateRecipe(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "rid")
	var body recipeBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	existing, err := dbrecipe.GetRecipe(conn, rid)
	if err != nil {
		writeError(w, http.StatusNotFound, "recipe not found")
		return
	}
	uid := getUID(r)
	if existing.AuthorUID != uid {
		writeError(w, http.StatusForbidden, "not the author")
		return
	}

	recipe, err := dbrecipe.UpdateRecipe(conn, rid, body.Name, body.Steps, body.PrepTime, body.CookTime, body.Servings)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update recipe")
		return
	}

	// Replace ingredients
	dbrecipe.ClearRecipeIngredients(conn, rid)
	for _, ri := range body.Ingredients {
		ing, err := dbingredient.GetOrCreateIngredient(conn, ri.Name)
		if err != nil {
			continue
		}
		dbrecipe.AddIngredientToRecipe(conn, recipe.RID, ing.IID, ri.Quantity, ri.Unit)
	}

	// Replace equipment
	dbrecipe.ClearRecipeEquipment(conn, rid)
	for _, re := range body.Equipment {
		eq, err := equipment.GetOrCreateEquipment(conn, re.Name)
		if err != nil {
			continue
		}
		dbrecipe.AddEquipmentToRecipe(conn, recipe.RID, eq.EID)
	}

	full, err := dbrecipe.GetRecipe(conn, rid)
	if err != nil {
		writeJSON(w, http.StatusOK, recipe)
		return
	}
	writeJSON(w, http.StatusOK, full)
}

func handleDeleteRecipe(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "rid")
	existing, err := dbrecipe.GetRecipe(conn, rid)
	if err != nil {
		writeError(w, http.StatusNotFound, "recipe not found")
		return
	}
	uid := getUID(r)
	if existing.AuthorUID != uid {
		writeError(w, http.StatusForbidden, "not the author")
		return
	}
	if err := dbrecipe.DeleteRecipe(conn, rid); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete recipe")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleAssignStory(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "rid")
	var body struct {
		StoryID      *string `json:"story_id"`
		DisableStory bool    `json:"disable_story"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	existing, err := dbrecipe.GetRecipe(conn, rid)
	if err != nil {
		writeError(w, http.StatusNotFound, "recipe not found")
		return
	}
	uid := getUID(r)
	if existing.AuthorUID != uid {
		writeError(w, http.StatusForbidden, "not the author")
		return
	}
	if err := dbstory.AssignStoryToRecipe(conn, rid, body.StoryID, body.DisableStory); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to assign story")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Ingredient & equipment handlers ---

func handleListIngredients(w http.ResponseWriter, r *http.Request) {
	ings, err := dbingredient.ListIngredients(conn)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list ingredients")
		return
	}
	if ings == nil {
		ings = []models.Ingredient{}
	}
	writeJSON(w, http.StatusOK, ings)
}

func handleListEquipment(w http.ResponseWriter, r *http.Request) {
	eqs, err := equipment.ListEquipment(conn)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list equipment")
		return
	}
	if eqs == nil {
		eqs = []models.Equipment{}
	}
	writeJSON(w, http.StatusOK, eqs)
}

// --- Story handlers ---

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

// --- Family handlers ---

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
		UID string `json:"uid"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := dbfamily.AddMember(conn, fid, body.UID); err != nil {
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
