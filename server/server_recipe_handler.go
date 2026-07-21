package server

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/ikopke23/larder/db/equipment"
	dbfamily "github.com/ikopke23/larder/db/family"
	dbingredient "github.com/ikopke23/larder/db/ingredient"
	dbrecipe "github.com/ikopke23/larder/db/recipe"
	dbstory "github.com/ikopke23/larder/db/story"
	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/ikopke23/larder/models"
)

type recipeBody struct {
	Name        string                    `json:"name"`
	Sections    []models.RecipeSection    `json:"sections"`
	PrepTime    int                       `json:"prep_time"`
	CookTime    int                       `json:"cook_time"`
	Servings    int                       `json:"servings"`
	Ingredients []models.RecipeIngredient `json:"ingredients"`
	Equipment   []models.RecipeEquipment  `json:"equipment"`
	FamilyIDs   []string                  `json:"family_ids"`
	IsPublic    *bool                     `json:"is_public"`
	Calories    int                       `json:"calories"`
	Carbs       int                       `json:"carbs"`
	Proteins    int                       `json:"proteins"`
	Fats        int                       `json:"fats"`
	Source      *string                   `json:"source"`
}

func handleListRecipes(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	ing := r.URL.Query().Get("ingredient")
	family := r.URL.Query().Get("family")
	uid := tryGetUID(r)
	recipes, err := dbrecipe.ListRecipes(conn, name, ing, family, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list recipes")
		return
	}
	writeJSON(w, http.StatusOK, coalesceSlice(recipes))
}

func handleCreateRecipe(w http.ResponseWriter, r *http.Request) {
	var body recipeBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	uid := getUID(r)
	recipe, err := dbrecipe.CreateRecipe(conn, uid, body.Name, body.Sections, body.PrepTime, body.CookTime, body.Servings, body.Calories, body.Carbs, body.Proteins, body.Fats)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create recipe")
		return
	}

	// Upsert ingredients
	for pos, ri := range body.Ingredients {
		ing, err := dbingredient.GetOrCreateIngredient(conn, ri.Name)
		if err != nil {
			continue
		}
		dbrecipe.AddIngredientToRecipe(conn, recipe.RID, ing.IID, ri.Quantity, ri.Unit, ri.Section, pos)
	}

	// Upsert equipment
	for _, re := range body.Equipment {
		eq, err := equipment.GetOrCreateEquipment(conn, re.Name)
		if err != nil {
			continue
		}
		dbrecipe.AddEquipmentToRecipe(conn, recipe.RID, eq.EID)
	}

	// Assign families (conditionally include Public)
	if body.IsPublic == nil || *body.IsPublic {
		if publicFID, err := dbfamily.GetOrCreatePublicFamily(conn); err == nil {
			dbrecipe.AddFamilyToRecipe(conn, recipe.RID, publicFID)
		}
	}
	for _, fid := range body.FamilyIDs {
		dbrecipe.AddFamilyToRecipe(conn, recipe.RID, fid)
	}

	if err := dbrecipe.SetRecipeSource(conn, recipe.RID, body.Source); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to set recipe source")
		return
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
	if !recipe.IsPublic {
		uid := tryGetUID(r)
		if uid == "" || !dbrecipe.UserCanAccessRecipe(conn, rid, uid) {
			writeError(w, http.StatusNotFound, "recipe not found")
			return
		}
	}
	if username, err := dbusers.GetUsernameByUID(conn, recipe.AuthorUID); err == nil {
		recipe.AuthorUsername = username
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
	if !requireOwner(w, existing.AuthorUID, uid) {
		return
	}

	recipe, err := dbrecipe.UpdateRecipe(conn, rid, body.Name, body.Sections, body.PrepTime, body.CookTime, body.Servings, body.Calories, body.Carbs, body.Proteins, body.Fats)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update recipe")
		return
	}

	// Replace ingredients
	dbrecipe.ClearRecipeIngredients(conn, rid)
	for pos, ri := range body.Ingredients {
		ing, err := dbingredient.GetOrCreateIngredient(conn, ri.Name)
		if err != nil {
			continue
		}
		dbrecipe.AddIngredientToRecipe(conn, recipe.RID, ing.IID, ri.Quantity, ri.Unit, ri.Section, pos)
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

	// Replace families (conditionally include Public)
	dbrecipe.ClearRecipeFamilies(conn, rid)
	if body.IsPublic == nil || *body.IsPublic {
		if publicFID, err := dbfamily.GetOrCreatePublicFamily(conn); err == nil {
			dbrecipe.AddFamilyToRecipe(conn, rid, publicFID)
		}
	}
	for _, fid := range body.FamilyIDs {
		dbrecipe.AddFamilyToRecipe(conn, rid, fid)
	}

	if err := dbrecipe.SetRecipeSource(conn, rid, body.Source); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to set recipe source")
		return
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
	if !requireOwner(w, existing.AuthorUID, uid) {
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
	if !requireOwner(w, existing.AuthorUID, uid) {
		return
	}
	if err := dbstory.AssignStoryToRecipe(conn, rid, body.StoryID, body.DisableStory); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to assign story")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
