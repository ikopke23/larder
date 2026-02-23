package ingredient

import (
	"context"
	"fmt"
	"strings"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

func GetOrCreateIngredient(conn *pgxpool.Pool, name string) (*models.Ingredient, error) {
	ing := &models.Ingredient{}
	err := conn.QueryRow(context.Background(),
		`INSERT INTO ingredient (name) VALUES ($1)
		 ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
		 RETURNING iid, name`,
		strings.ToLower(name),
	).Scan(&ing.IID, &ing.Name)
	if err != nil {
		return nil, fmt.Errorf("get or create ingredient: %w", err)
	}
	return ing, nil
}

func ListIngredients(conn *pgxpool.Pool) ([]models.Ingredient, error) {
	rows, err := conn.Query(context.Background(), `SELECT iid, name FROM ingredient ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list ingredients: %w", err)
	}
	defer rows.Close()

	var result []models.Ingredient
	for rows.Next() {
		var ing models.Ingredient
		if err := rows.Scan(&ing.IID, &ing.Name); err != nil {
			return nil, err
		}
		result = append(result, ing)
	}
	return result, nil
}
