package recipe

import (
	"context"
	"fmt"
	"strings"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	sqlCreateRecipe = `
        INSERT INTO recipe (author_uid, name, steps, prep_time, cook_time, servings)
        VALUES ($1, $2, $3, $4, $5, $6)
        RETURNING rid, author_uid, name, steps, prep_time, cook_time, servings, story_id, disable_story, created_at`

	sqlGetRecipe = `
        SELECT rid, author_uid, name, steps, prep_time, cook_time, servings, story_id, disable_story, created_at
        FROM recipe WHERE rid = $1`

	sqlGetRecipeIngredients = `
        SELECT i.iid, i.name, ri.quantity, ri.unit
        FROM recipe_ingredient ri JOIN ingredient i ON ri.iid = i.iid
        WHERE ri.rid = $1`

	sqlGetRecipeEquipment = `
        SELECT e.eid, e.name FROM recipe_equipment re
        JOIN equipment e ON re.eid = e.eid WHERE re.rid = $1`

	sqlListRecipesBase = `
        SELECT DISTINCT r.rid, r.author_uid, r.name, r.steps, r.prep_time, r.cook_time, r.servings, r.story_id, r.disable_story, r.created_at
        FROM recipe r`

	sqlListRecipesOrder = ` ORDER BY r.created_at DESC`

	sqlUpdateRecipe = `
        UPDATE recipe SET name=$1, steps=$2, prep_time=$3, cook_time=$4, servings=$5
        WHERE rid=$6
        RETURNING rid, author_uid, name, steps, prep_time, cook_time, servings, story_id, disable_story, created_at`

	sqlDeleteRecipe = `DELETE FROM recipe WHERE rid = $1`

	sqlAddIngredientToRecipe = `
        INSERT INTO recipe_ingredient (rid, iid, quantity, unit) VALUES ($1, $2, $3, $4)
        ON CONFLICT (rid, iid) DO UPDATE SET quantity = EXCLUDED.quantity, unit = EXCLUDED.unit`

	sqlAddEquipmentToRecipe = `
        INSERT INTO recipe_equipment (rid, eid) VALUES ($1, $2) ON CONFLICT DO NOTHING`

	sqlClearRecipeIngredients = `DELETE FROM recipe_ingredient WHERE rid = $1`

	sqlClearRecipeEquipment = `DELETE FROM recipe_equipment WHERE rid = $1`

	sqlAddFamilyToRecipe = `
        INSERT INTO recipe_family (rid, fid) VALUES ($1, $2) ON CONFLICT DO NOTHING`

	sqlClearRecipeFamilies = `DELETE FROM recipe_family WHERE rid = $1`
)

func CreateRecipe(conn *pgxpool.Pool, authorUID, name string, steps []string, prepTime, cookTime, servings int) (*models.Recipe, error) {
	r := &models.Recipe{}
	err := conn.QueryRow(context.Background(), sqlCreateRecipe,
		authorUID, name, steps, prepTime, cookTime, servings,
	).Scan(&r.RID, &r.AuthorUID, &r.Name, &r.Steps, &r.PrepTime, &r.CookTime, &r.Servings, &r.StoryID, &r.DisableStory, &r.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create recipe: %w", err)
	}
	return r, nil
}

func GetRecipe(conn *pgxpool.Pool, rid string) (*models.Recipe, error) {
	r := &models.Recipe{}
	err := conn.QueryRow(context.Background(), sqlGetRecipe, rid).
		Scan(&r.RID, &r.AuthorUID, &r.Name, &r.Steps, &r.PrepTime, &r.CookTime, &r.Servings, &r.StoryID, &r.DisableStory, &r.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get recipe: %w", err)
	}

	// Load ingredients
	ingRows, err := conn.Query(context.Background(), sqlGetRecipeIngredients, rid)
	if err != nil {
		return nil, err
	}
	defer ingRows.Close()
	for ingRows.Next() {
		var ri models.RecipeIngredient
		if err := ingRows.Scan(&ri.IID, &ri.Name, &ri.Quantity, &ri.Unit); err != nil {
			return nil, err
		}
		r.Ingredients = append(r.Ingredients, ri)
	}

	// Load equipment
	eqRows, err := conn.Query(context.Background(), sqlGetRecipeEquipment, rid)
	if err != nil {
		return nil, err
	}
	defer eqRows.Close()
	for eqRows.Next() {
		var eq models.RecipeEquipment
		if err := eqRows.Scan(&eq.EID, &eq.Name); err != nil {
			return nil, err
		}
		r.Equipment = append(r.Equipment, eq)
	}

	return r, nil
}

func ListRecipes(conn *pgxpool.Pool, nameFilter, ingredientFilter string) ([]models.Recipe, error) {
	query := sqlListRecipesBase
	args := []any{}
	argN := 1

	if ingredientFilter != "" {
		query += fmt.Sprintf(` JOIN recipe_ingredient ri ON r.rid = ri.rid JOIN ingredient i ON ri.iid = i.iid AND i.name LIKE $%d`, argN)
		args = append(args, "%"+strings.ToLower(ingredientFilter)+"%")
		argN++
	}

	if nameFilter != "" {
		query += fmt.Sprintf(` WHERE r.name ILIKE $%d`, argN)
		args = append(args, "%"+nameFilter+"%")
		argN++
	}

	query += sqlListRecipesOrder

	rows, err := conn.Query(context.Background(), query, args...)
	if err != nil {
		return nil, fmt.Errorf("list recipes: %w", err)
	}
	defer rows.Close()

	var recipes []models.Recipe
	for rows.Next() {
		var r models.Recipe
		if err := rows.Scan(&r.RID, &r.AuthorUID, &r.Name, &r.Steps, &r.PrepTime, &r.CookTime, &r.Servings, &r.StoryID, &r.DisableStory, &r.CreatedAt); err != nil {
			return nil, err
		}
		recipes = append(recipes, r)
	}
	return recipes, nil
}

func UpdateRecipe(conn *pgxpool.Pool, rid, name string, steps []string, prepTime, cookTime, servings int) (*models.Recipe, error) {
	r := &models.Recipe{}
	err := conn.QueryRow(context.Background(), sqlUpdateRecipe,
		name, steps, prepTime, cookTime, servings, rid,
	).Scan(&r.RID, &r.AuthorUID, &r.Name, &r.Steps, &r.PrepTime, &r.CookTime, &r.Servings, &r.StoryID, &r.DisableStory, &r.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("update recipe: %w", err)
	}
	return r, nil
}

func DeleteRecipe(conn *pgxpool.Pool, rid string) error {
	_, err := conn.Exec(context.Background(), sqlDeleteRecipe, rid)
	return err
}

func AddIngredientToRecipe(conn *pgxpool.Pool, rid, iid string, quantity float64, unit string) error {
	_, err := conn.Exec(context.Background(), sqlAddIngredientToRecipe, rid, iid, quantity, unit)
	return err
}

func AddEquipmentToRecipe(conn *pgxpool.Pool, rid, eid string) error {
	_, err := conn.Exec(context.Background(), sqlAddEquipmentToRecipe, rid, eid)
	return err
}

func ClearRecipeIngredients(conn *pgxpool.Pool, rid string) error {
	_, err := conn.Exec(context.Background(), sqlClearRecipeIngredients, rid)
	return err
}

func ClearRecipeEquipment(conn *pgxpool.Pool, rid string) error {
	_, err := conn.Exec(context.Background(), sqlClearRecipeEquipment, rid)
	return err
}

func AddFamilyToRecipe(conn *pgxpool.Pool, rid, fid string) error {
	_, err := conn.Exec(context.Background(), sqlAddFamilyToRecipe, rid, fid)
	return err
}

func ClearRecipeFamilies(conn *pgxpool.Pool, rid string) error {
	_, err := conn.Exec(context.Background(), sqlClearRecipeFamilies, rid)
	return err
}
