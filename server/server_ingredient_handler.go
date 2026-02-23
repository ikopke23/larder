package server

import (
	"net/http"

	"github.com/ikopke23/larder/db/equipment"
	dbingredient "github.com/ikopke23/larder/db/ingredient"
	"github.com/ikopke23/larder/models"
)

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
