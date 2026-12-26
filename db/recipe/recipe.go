package recipe

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ikopke23/larder/db/dbtx"
	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	sqlCreateRecipe = `
        INSERT INTO recipe (author_uid, name, prep_time, cook_time, servings, calories, carbs, proteins, fats)
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
        RETURNING rid, author_uid, name, prep_time, cook_time, servings, story_id, disable_story, created_at`

	sqlCreateImportedRecipe = `
        INSERT INTO recipe (author_uid, name, prep_time, cook_time, servings, calories, carbs, proteins, fats, source, external_id)
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
        RETURNING rid, author_uid, name, prep_time, cook_time, servings, story_id, disable_story, created_at`

	sqlGetRecipeIDBySource = `
        SELECT rid FROM recipe WHERE source = $1 AND external_id = $2`

	sqlGetRecipe = `
        SELECT rid, author_uid, name, prep_time, cook_time, servings, story_id, disable_story, created_at,
            EXISTS(SELECT 1 FROM recipe_family rf JOIN family f ON rf.fid = f.fid
                   WHERE rf.rid = recipe.rid AND f.name = 'Public') AS is_public,
				   calories, carbs, proteins, fats, source, external_id
        FROM recipe WHERE rid = $1`

	sqlGetRecipeIngredients = `
        SELECT i.iid, i.name, ri.quantity, ri.unit, ri.ing_section, ri.position
        FROM recipe_ingredient ri JOIN ingredient i ON ri.iid = i.iid
        WHERE ri.rid = $1
        ORDER BY ri.position`

	// The non-system families a recipe is shared with. The Public family is a
	// system family and is reported through is_public instead, so it is left out
	// here: the edit form's checkboxes cover user families only.
	sqlGetRecipeFamilies = `
        SELECT rf.fid FROM recipe_family rf
        JOIN family f ON f.fid = rf.fid
        WHERE rf.rid = $1 AND NOT f.is_system
        ORDER BY f.created_at`

	sqlGetRecipeEquipment = `
        SELECT e.eid, e.name FROM recipe_equipment re
        JOIN equipment e ON re.eid = e.eid WHERE re.rid = $1`

	sqlListRecipesSelect = `
        SELECT DISTINCT r.rid, r.author_uid, COALESCE(u.username, '') AS author_username,
            r.name, r.prep_time, r.cook_time, r.servings,
            r.story_id, r.disable_story, r.created_at,
            EXISTS(SELECT 1 FROM recipe_family rf2 JOIN family f2 ON rf2.fid = f2.fid
                   WHERE rf2.rid = r.rid AND f2.name = 'Public') AS is_public,
            r.calories, r.carbs, r.proteins, r.fats`

	sqlListRecipesFrom = `
        FROM recipe r
        LEFT JOIN users u ON u.uid = r.author_uid`

	// Ingredients for a whole page of list results in one round trip.
	sqlListRecipesIngredients = `
        SELECT ri.rid, i.iid, i.name, ri.quantity, ri.unit, ri.ing_section, ri.position
        FROM recipe_ingredient ri JOIN ingredient i ON ri.iid = i.iid
        WHERE ri.rid = ANY($1::uuid[])
        ORDER BY ri.rid, ri.position`

	sqlListRecipesOrder = ` ORDER BY r.created_at DESC`

	// An author's public recipes: those shared with a system (Public) family.
	sqlPublicRecipesByAuthorWhere = `
        WHERE r.author_uid = $1
          AND EXISTS(SELECT 1 FROM recipe_family rf JOIN family f ON f.fid = rf.fid
                     WHERE rf.rid = r.rid AND f.is_system)`

	sqlListPublicRecipesByAuthor = sqlListRecipesSelect + sqlListRecipesFrom + sqlPublicRecipesByAuthorWhere + `
        ORDER BY r.created_at DESC, r.rid
        LIMIT $2 OFFSET $3`

	sqlCountPublicRecipesByAuthor = `SELECT COUNT(*) FROM recipe r` + sqlPublicRecipesByAuthorWhere

	sqlUpdateRecipe = `
        UPDATE recipe SET name=$1, prep_time=$2, cook_time=$3, servings=$4,
            calories=$5, carbs=$6, proteins=$7, fats=$8
        WHERE rid=$9
        RETURNING rid, author_uid, name, prep_time, cook_time, servings, story_id, disable_story, created_at`

	sqlDeleteRecipe = `DELETE FROM recipe WHERE rid = $1`

	sqlAddIngredientToRecipe = `
        INSERT INTO recipe_ingredient (rid, iid, quantity, unit, ing_section, position)
        VALUES ($1, $2, $3, $4, $5, $6)
        ON CONFLICT (rid, iid) DO UPDATE
          SET quantity = EXCLUDED.quantity, unit = EXCLUDED.unit,
              ing_section = EXCLUDED.ing_section, position = EXCLUDED.position`

	sqlAddEquipmentToRecipe = `
        INSERT INTO recipe_equipment (rid, eid) VALUES ($1, $2) ON CONFLICT DO NOTHING`

	sqlClearRecipeIngredients = `DELETE FROM recipe_ingredient WHERE rid = $1`

	sqlClearRecipeEquipment = `DELETE FROM recipe_equipment WHERE rid = $1`

	sqlAddFamilyToRecipe = `
        INSERT INTO recipe_family (rid, fid) VALUES ($1, $2) ON CONFLICT DO NOTHING`

	sqlClearRecipeFamilies = `DELETE FROM recipe_family WHERE rid = $1`

	sqlInsertSection = `
        INSERT INTO recipe_section (rid, title, steps, position) VALUES ($1, $2, $3, $4)`

	sqlGetSections = `
        SELECT section_id, title, steps, position FROM recipe_section
        WHERE rid = $1 ORDER BY position`

	sqlClearSections = `DELETE FROM recipe_section WHERE rid = $1`

	sqlSetRecipeSource = `UPDATE recipe SET source = $2 WHERE rid = $1`
)

// SetRecipeSource sets (or clears) the free-text/URL provenance of a
// user-owned recipe. It never touches external_id, which is reserved for
// catalog imports. A nil or blank source stores NULL.
func SetRecipeSource(conn *pgxpool.Pool, rid string, source *string) error {
	var val *string
	if source != nil {
		if s := strings.TrimSpace(*source); s != "" {
			val = &s
		}
	}
	if _, err := conn.Exec(context.Background(), sqlSetRecipeSource, rid, val); err != nil {
		return fmt.Errorf("set recipe source: %w", err)
	}
	return nil
}

func SetRecipeSections(conn dbtx.Querier, rid string, sections []models.RecipeSection) error {
	if _, err := conn.Exec(context.Background(), sqlClearSections, rid); err != nil {
		return fmt.Errorf("clear sections: %w", err)
	}
	for _, s := range sections {
		if _, err := conn.Exec(context.Background(), sqlInsertSection, rid, s.Title, s.Steps, s.Position); err != nil {
			return fmt.Errorf("insert section: %w", err)
		}
	}
	return nil
}

func loadSections(conn *pgxpool.Pool, rid string) ([]models.RecipeSection, error) {
	rows, err := conn.Query(context.Background(), sqlGetSections, rid)
	if err != nil {
		return nil, fmt.Errorf("query sections: %w", err)
	}
	defer rows.Close()

	var sections []models.RecipeSection
	for rows.Next() {
		var s models.RecipeSection
		if err := rows.Scan(&s.SectionID, &s.Title, &s.Steps, &s.Position); err != nil {
			return nil, fmt.Errorf("scan section: %w", err)
		}
		sections = append(sections, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("scan sections: %w", err)
	}
	return sections, nil
}

func CreateRecipe(conn *pgxpool.Pool, authorUID, name string, sections []models.RecipeSection, prepTime int, cookTime int, servings int, calories int, carbs int, proteins int, fats int) (*models.Recipe, error) {
	r := &models.Recipe{}
	err := conn.QueryRow(context.Background(), sqlCreateRecipe,
		authorUID, name, prepTime, cookTime, servings, calories, carbs, proteins, fats,
	).Scan(&r.RID, &r.AuthorUID, &r.Name, &r.PrepTime, &r.CookTime, &r.Servings, &r.StoryID, &r.DisableStory, &r.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create recipe: %w", err)
	}
	if err := SetRecipeSections(conn, r.RID, sections); err != nil {
		return nil, err
	}
	r.Sections = sections
	return r, nil
}

// CreateImportedRecipe is CreateRecipe for recipes pulled from an external
// catalog: it stamps a (source, external_id) provenance pair so repeated
// imports can be deduped via GetRecipeIDBySource.
func CreateImportedRecipe(conn dbtx.Querier, authorUID, name string, sections []models.RecipeSection, prepTime, cookTime, servings, calories, carbs, proteins, fats int, source, externalID string) (*models.Recipe, error) {
	r := &models.Recipe{}
	err := conn.QueryRow(context.Background(), sqlCreateImportedRecipe,
		authorUID, name, prepTime, cookTime, servings, calories, carbs, proteins, fats, source, externalID,
	).Scan(&r.RID, &r.AuthorUID, &r.Name, &r.PrepTime, &r.CookTime, &r.Servings, &r.StoryID, &r.DisableStory, &r.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create imported recipe: %w", err)
	}
	if err := SetRecipeSections(conn, r.RID, sections); err != nil {
		return nil, err
	}
	r.Sections = sections
	return r, nil
}

// GetRecipeIDBySource returns the rid of a recipe previously imported under the
// given (source, external_id), or "" if none exists. A missing row is not an
// error — it just means the recipe is new and should be created.
func GetRecipeIDBySource(conn *pgxpool.Pool, source, externalID string) (string, error) {
	var rid string
	err := conn.QueryRow(context.Background(), sqlGetRecipeIDBySource, source, externalID).Scan(&rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get recipe by source: %w", err)
	}
	return rid, nil
}

func GetRecipe(conn *pgxpool.Pool, rid string) (*models.Recipe, error) {
	r := &models.Recipe{}
	err := conn.QueryRow(context.Background(), sqlGetRecipe, rid).
		Scan(&r.RID, &r.AuthorUID, &r.Name, &r.PrepTime, &r.CookTime, &r.Servings, &r.StoryID, &r.DisableStory, &r.CreatedAt, &r.IsPublic, &r.Calories, &r.Carbs, &r.Proteins, &r.Fats, &r.Source, &r.ExternalID)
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
		if err := ingRows.Scan(&ri.IID, &ri.Name, &ri.Quantity, &ri.Unit, &ri.Section, &ri.Position); err != nil {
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

	// Load the families this recipe is shared with
	famRows, err := conn.Query(context.Background(), sqlGetRecipeFamilies, rid)
	if err != nil {
		return nil, err
	}
	defer famRows.Close()
	for famRows.Next() {
		var fid string
		if err := famRows.Scan(&fid); err != nil {
			return nil, err
		}
		r.FamilyIDs = append(r.FamilyIDs, fid)
	}
	if err := famRows.Err(); err != nil {
		return nil, err
	}

	// Load sections
	sections, err := loadSections(conn, rid)
	if err != nil {
		return nil, err
	}
	r.Sections = sections

	return r, nil
}

func ListRecipes(conn *pgxpool.Pool, nameFilter string, ingredientFilters []string, familyFilter, userUID string) ([]models.Recipe, error) {
	searching := len(ingredientFilters) > 0

	args := []any{}
	argN := 1

	// When searching by ingredient, the pill list is the first placeholder ($1),
	// keeping the remaining filters' argument order unchanged. Terms are lowercased
	// to match how ingredient names are stored (see ingredient.GetOrCreateIngredient).
	var pillsArg int
	if searching {
		terms := make([]string, len(ingredientFilters))
		for i, t := range ingredientFilters {
			terms[i] = strings.ToLower(t)
		}
		args = append(args, terms)
		pillsArg = argN
		argN++
	}

	query := sqlListRecipesSelect
	if searching {
		// match_count: how many of the searched pills this recipe satisfies
		// (substring match). Drives the X/N badge and full-matches-first ordering.
		query += fmt.Sprintf(`,
            (SELECT count(*) FROM unnest($%d::text[]) AS term
             WHERE EXISTS(SELECT 1 FROM recipe_ingredient ri JOIN ingredient i ON ri.iid = i.iid
                          WHERE ri.rid = r.rid AND i.name LIKE '%%' || term || '%%')) AS match_count`, pillsArg)
	}
	query += sqlListRecipesFrom

	// Visibility filtering via WHERE EXISTS so recipes with no family rows are not eliminated
	if userUID != "" {
		query += fmt.Sprintf(` WHERE (
            r.author_uid = $%d::uuid
            OR EXISTS(SELECT 1 FROM recipe_family rf JOIN family f ON rf.fid = f.fid
                      WHERE rf.rid = r.rid AND f.name = 'Public')
            OR EXISTS(SELECT 1 FROM recipe_family rf JOIN user_in_family uif ON rf.fid = uif.fid
                      WHERE rf.rid = r.rid AND uif.uid = $%d::uuid)
        )`, argN, argN)
		args = append(args, userUID)
		argN++
	} else {
		query += ` WHERE EXISTS(
            SELECT 1 FROM recipe_family rf
            JOIN family f ON rf.fid = f.fid
            WHERE rf.rid = r.rid AND f.name = 'Public'
        )`
	}

	if nameFilter != "" {
		query += fmt.Sprintf(` AND LOWER(r.name) LIKE $%d`, argN)
		args = append(args, "%"+strings.ToLower(nameFilter)+"%")
		argN++
	}

	if familyFilter != "" {
		query += fmt.Sprintf(` AND EXISTS(
            SELECT 1 FROM recipe_family rf2
            WHERE rf2.rid = r.rid AND rf2.fid = $%d)`, argN)
		args = append(args, familyFilter)
		argN++
	}

	// Restrict to recipes matching at least one searched ingredient (partial
	// matches are kept and surfaced via match_count / the X/N badge).
	if searching {
		query += fmt.Sprintf(` AND EXISTS(
            SELECT 1 FROM recipe_ingredient ri JOIN ingredient i ON ri.iid = i.iid
            WHERE ri.rid = r.rid
              AND i.name LIKE ANY(SELECT '%%' || term || '%%' FROM unnest($%d::text[]) term))`, pillsArg)
	}

	if searching {
		query += ` ORDER BY match_count DESC, r.created_at DESC`
	} else {
		query += sqlListRecipesOrder
	}

	rows, err := conn.Query(context.Background(), query, args...)
	if err != nil {
		return nil, fmt.Errorf("list recipes: %w", err)
	}
	defer rows.Close()

	var recipes []models.Recipe
	for rows.Next() {
		var r models.Recipe
		if searching {
			if err := rows.Scan(&r.RID, &r.AuthorUID, &r.AuthorUsername, &r.Name, &r.PrepTime, &r.CookTime, &r.Servings, &r.StoryID, &r.DisableStory, &r.CreatedAt, &r.IsPublic, &r.Calories, &r.Carbs, &r.Proteins, &r.Fats, &r.MatchCount); err != nil {
				return nil, err
			}
		} else {
			if err := rows.Scan(&r.RID, &r.AuthorUID, &r.AuthorUsername, &r.Name, &r.PrepTime, &r.CookTime, &r.Servings, &r.StoryID, &r.DisableStory, &r.CreatedAt, &r.IsPublic, &r.Calories, &r.Carbs, &r.Proteins, &r.Fats); err != nil {
				return nil, err
			}
		}
		recipes = append(recipes, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list recipes: %w", err)
	}
	rows.Close()

	if err := attachIngredients(conn, recipes); err != nil {
		return nil, err
	}
	return recipes, nil
}

// ListPublicRecipesByAuthor returns one page of the author's public recipes
// (shared with a system family), newest first, with ingredients attached, plus
// the total number of such recipes.
func ListPublicRecipesByAuthor(conn *pgxpool.Pool, uid string, offset, limit int) ([]models.Recipe, int, error) {
	var total int
	if err := conn.QueryRow(context.Background(), sqlCountPublicRecipesByAuthor, uid).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count public recipes by author: %w", err)
	}

	rows, err := conn.Query(context.Background(), sqlListPublicRecipesByAuthor, uid, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list public recipes by author: %w", err)
	}
	defer rows.Close()

	var recipes []models.Recipe
	for rows.Next() {
		var r models.Recipe
		if err := rows.Scan(&r.RID, &r.AuthorUID, &r.AuthorUsername, &r.Name, &r.PrepTime, &r.CookTime, &r.Servings, &r.StoryID, &r.DisableStory, &r.CreatedAt, &r.IsPublic, &r.Calories, &r.Carbs, &r.Proteins, &r.Fats); err != nil {
			return nil, 0, fmt.Errorf("scan public recipe by author: %w", err)
		}
		recipes = append(recipes, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("list public recipes by author: %w", err)
	}
	rows.Close()

	if err := attachIngredients(conn, recipes); err != nil {
		return nil, 0, err
	}
	return recipes, total, nil
}

// attachIngredients fills Ingredients on each recipe, in position order, with
// a single query for the whole slice.
func attachIngredients(conn *pgxpool.Pool, recipes []models.Recipe) error {
	if len(recipes) == 0 {
		return nil
	}
	rids := make([]string, len(recipes))
	byRID := make(map[string]*models.Recipe, len(recipes))
	for i := range recipes {
		rids[i] = recipes[i].RID
		byRID[recipes[i].RID] = &recipes[i]
	}
	rows, err := conn.Query(context.Background(), sqlListRecipesIngredients, rids)
	if err != nil {
		return fmt.Errorf("list recipe ingredients: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var rid string
		var ri models.RecipeIngredient
		if err := rows.Scan(&rid, &ri.IID, &ri.Name, &ri.Quantity, &ri.Unit, &ri.Section, &ri.Position); err != nil {
			return fmt.Errorf("scan recipe ingredient: %w", err)
		}
		if r := byRID[rid]; r != nil {
			r.Ingredients = append(r.Ingredients, ri)
		}
	}
	return rows.Err()
}

const sqlListRecipesByUser = `
SELECT r.rid, r.author_uid, u.username AS author_username,
    r.name, r.prep_time, r.cook_time, r.servings, r.story_id,
    r.disable_story, r.created_at, r.calories, r.carbs, r.proteins, r.fats,
    COALESCE(ru.times_cooked, 0) AS times_cooked,
    EXISTS(SELECT 1 FROM recipe_family rf JOIN family f ON rf.fid = f.fid
           WHERE rf.rid = r.rid AND f.name = 'Public') AS is_public
FROM recipe r
JOIN users u ON r.author_uid = u.uid
LEFT JOIN recipe_user ru ON r.rid = ru.rid AND ru.uid = $1
WHERE r.author_uid = $1
ORDER BY
    CASE WHEN $3 = 'times_cooked' THEN COALESCE(ru.times_cooked, 0) END DESC NULLS LAST,
    CASE WHEN $3 != 'times_cooked' THEN r.created_at END DESC NULLS LAST
LIMIT $2`

func ListRecipesByUser(conn *pgxpool.Pool, uid string, limit int, sort string) ([]models.Recipe, error) {
	rows, err := conn.Query(context.Background(), sqlListRecipesByUser, uid, limit, sort)
	if err != nil {
		return nil, fmt.Errorf("list recipes by user: %w", err)
	}
	defer rows.Close()

	var recipes []models.Recipe
	for rows.Next() {
		var r models.Recipe
		var timesCoooked int
		if err := rows.Scan(
			&r.RID, &r.AuthorUID, &r.AuthorUsername,
			&r.Name, &r.PrepTime, &r.CookTime, &r.Servings, &r.StoryID,
			&r.DisableStory, &r.CreatedAt, &r.Calories, &r.Carbs, &r.Proteins, &r.Fats,
			&timesCoooked, &r.IsPublic,
		); err != nil {
			return nil, fmt.Errorf("list recipes by user: scan: %w", err)
		}
		r.Ingredients = []models.RecipeIngredient{}
		r.Equipment = []models.RecipeEquipment{}
		r.Sections = []models.RecipeSection{}
		recipes = append(recipes, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list recipes by user: iterate: %w", err)
	}
	return recipes, nil
}

func UpdateRecipe(conn *pgxpool.Pool, rid, name string, sections []models.RecipeSection, prepTime, cookTime, servings, calories, carbs, proteins, fats int) (*models.Recipe, error) {
	r := &models.Recipe{}
	err := conn.QueryRow(context.Background(), sqlUpdateRecipe,
		name, prepTime, cookTime, servings, calories, carbs, proteins, fats, rid,
	).Scan(&r.RID, &r.AuthorUID, &r.Name, &r.PrepTime, &r.CookTime, &r.Servings, &r.StoryID, &r.DisableStory, &r.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("update recipe: %w", err)
	}
	if err := SetRecipeSections(conn, rid, sections); err != nil {
		return nil, err
	}
	r.Sections = sections
	return r, nil
}

func DeleteRecipe(conn *pgxpool.Pool, rid string) error {
	_, err := conn.Exec(context.Background(), sqlDeleteRecipe, rid)
	return err
}

func AddIngredientToRecipe(conn dbtx.Querier, rid, iid string, quantity float64, unit, section string, position int) error {
	_, err := conn.Exec(context.Background(), sqlAddIngredientToRecipe, rid, iid, quantity, unit, section, position)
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

func AddFamilyToRecipe(conn dbtx.Querier, rid, fid string) error {
	_, err := conn.Exec(context.Background(), sqlAddFamilyToRecipe, rid, fid)
	return err
}

func ClearRecipeFamilies(conn *pgxpool.Pool, rid string) error {
	_, err := conn.Exec(context.Background(), sqlClearRecipeFamilies, rid)
	return err
}

// UserCanAccessRecipe returns true if uid is the recipe author or is a member
// of any family this recipe is shared with.
func UserCanAccessRecipe(conn *pgxpool.Pool, rid, uid string) bool {
	var count int
	// author always has access
	if conn.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM recipe WHERE rid = $1 AND author_uid = $2`, rid, uid,
	).Scan(&count) == nil && count > 0 {
		return true
	}
	// family member access
	conn.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM recipe_family rf
         JOIN user_in_family uif ON rf.fid = uif.fid
         WHERE rf.rid = $1 AND uif.uid = $2`, rid, uid,
	).Scan(&count)
	return count > 0
}
