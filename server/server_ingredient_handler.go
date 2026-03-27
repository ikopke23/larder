package server

import (
	"net/http"

	"github.com/ikopke23/larder/db/equipment"
	dbingredient "github.com/ikopke23/larder/db/ingredient"
)

func handleListIngredients(w http.ResponseWriter, r *http.Request) {
	ings, err := dbingredient.ListIngredients(conn)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list ingredients")
		return
	}
	writeJSON(w, http.StatusOK, coalesceSlice(ings))
}

func handleListEquipment(w http.ResponseWriter, r *http.Request) {
	eqs, err := equipment.ListEquipment(conn)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list equipment")
		return
	}
	writeJSON(w, http.StatusOK, coalesceSlice(eqs))
}
