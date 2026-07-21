// Package ingest orchestrates bulk recipe imports from external catalogs into
// larder's database. It ties together an external client (e.g. mealdb), the
// parser mapping, and the db layer, and is invoked by the `larder ingest`
// command — typically on a schedule.
package ingest

import (
	"context"
	"fmt"
	"log/slog"

	dbfamily "github.com/ikopke23/larder/db/family"
	dbingredient "github.com/ikopke23/larder/db/ingredient"
	dbrecipe "github.com/ikopke23/larder/db/recipe"
	dbusers "github.com/ikopke23/larder/db/users"
	"github.com/ikopke23/larder/mealdb"
	"github.com/ikopke23/larder/models"
	"github.com/ikopke23/larder/parser"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// systemUsername/systemEmail identify the non-login bot account that owns
	// every TheMealDB-imported recipe.
	systemUsername = "themealdb"
	systemEmail    = "themealdb@import.larder.local"
)

// MealDBStats summarizes an import run.
type MealDBStats struct {
	Categories int // seed categories crawled
	Discovered int // unique meal IDs seen across categories
	Imported   int // new recipes created
	Skipped    int // meal IDs already imported previously
	Failed     int // meal IDs that errored during fetch/persist
}

// MealDB runs a full two-pass import: enumerate categories, collect meal IDs,
// look up each meal, and persist any not already imported. It is idempotent —
// re-running only creates recipes whose (source, external_id) is new — so it is
// safe to schedule. Per-meal failures are logged and counted, not fatal; only a
// failure to set up prerequisites (system user, public family, category list)
// aborts the run.
func MealDB(ctx context.Context, conn *pgxpool.Pool, client *mealdb.Client) (MealDBStats, error) {
	var stats MealDBStats

	author, err := dbusers.GetOrCreateSystemUser(conn, systemUsername, systemEmail)
	if err != nil {
		return stats, fmt.Errorf("get or create system user: %w", err)
	}
	publicFID, err := dbfamily.GetOrCreatePublicFamily(conn)
	if err != nil {
		return stats, fmt.Errorf("get or create public family: %w", err)
	}

	categories, err := client.Categories(ctx)
	if err != nil {
		return stats, fmt.Errorf("list categories: %w", err)
	}
	stats.Categories = len(categories)

	seen := make(map[string]bool)
	for _, cat := range categories {
		if err := ctx.Err(); err != nil {
			return stats, err
		}

		ids, err := client.MealIDsByCategory(ctx, cat.Name)
		if err != nil {
			slog.Warn("mealdb: list category failed", "category", cat.Name, "err", err)
			continue
		}

		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return stats, err
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			stats.Discovered++

			if err := importMeal(ctx, conn, client, author.UID, publicFID, id); err != nil {
				switch {
				case err == errAlreadyImported:
					stats.Skipped++
				default:
					stats.Failed++
					slog.Warn("mealdb: import meal failed", "id", id, "err", err)
				}
				continue
			}
			stats.Imported++
		}
	}

	slog.Info("mealdb: import complete",
		"categories", stats.Categories, "discovered", stats.Discovered,
		"imported", stats.Imported, "skipped", stats.Skipped, "failed", stats.Failed)
	return stats, nil
}

// errAlreadyImported signals that a meal was previously imported and should be
// counted as skipped rather than failed.
var errAlreadyImported = fmt.Errorf("already imported")

func importMeal(ctx context.Context, conn *pgxpool.Pool, client *mealdb.Client, authorUID, publicFID, id string) error {
	existing, err := dbrecipe.GetRecipeIDBySource(conn, mealdb.SourceName, id)
	if err != nil {
		return fmt.Errorf("dedupe lookup: %w", err)
	}
	if existing != "" {
		return errAlreadyImported
	}

	meal, err := client.Meal(ctx, id)
	if err != nil {
		return fmt.Errorf("lookup: %w", err)
	}
	if meal == nil || meal.Name == "" {
		return fmt.Errorf("meal %s missing or unnamed", id)
	}

	pr := mealdb.ToParsedRecipe(meal)

	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	r, err := dbrecipe.CreateImportedRecipe(tx, authorUID, pr.Name, toModelSections(pr.Sections),
		pr.PrepTime, pr.CookTime, pr.Servings, 0, 0, 0, 0, mealdb.SourceName, id)
	if err != nil {
		return err
	}

	for pos, ing := range pr.Ingredients {
		dbIng, err := dbingredient.GetOrCreateIngredient(tx, ing.Name)
		if err != nil {
			return fmt.Errorf("ingredient %q: %w", ing.Name, err)
		}
		if err := dbrecipe.AddIngredientToRecipe(tx, r.RID, dbIng.IID, ing.Quantity, ing.Unit, ing.Section, pos); err != nil {
			return fmt.Errorf("attach ingredient %q: %w", ing.Name, err)
		}
	}

	if err := dbrecipe.AddFamilyToRecipe(tx, r.RID, publicFID); err != nil {
		return fmt.Errorf("mark public: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func toModelSections(sections []parser.ParsedSection) []models.RecipeSection {
	out := make([]models.RecipeSection, 0, len(sections))
	for _, s := range sections {
		out = append(out, models.RecipeSection{
			Title:    s.Title,
			Steps:    s.Steps,
			Position: s.Position,
		})
	}
	return out
}
