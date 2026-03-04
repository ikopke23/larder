package recipeuser

import (
	"context"
	"fmt"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

func GetRecipeUser(conn *pgxpool.Pool, rid, uid string) (*models.RecipeUser, error) {
	_, err := conn.Exec(context.Background(),
		`INSERT INTO recipe_user (rid, uid) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		rid, uid,
	)
	if err != nil {
		return nil, fmt.Errorf("upsert recipe_user: %w", err)
	}

	ru := &models.RecipeUser{}
	err = conn.QueryRow(context.Background(),
		`SELECT rid, uid, rating, notes, comment_count, times_cooked FROM recipe_user WHERE rid = $1 AND uid = $2`,
		rid, uid,
	).Scan(&ru.RID, &ru.UID, &ru.Rating, &ru.Notes, &ru.CommentCount, &ru.TimesCoooked)
	if err != nil {
		return nil, fmt.Errorf("get recipe_user: %w", err)
	}
	return ru, nil
}

func SetRating(conn *pgxpool.Pool, rid, uid string, rating int) error {
	_, err := conn.Exec(context.Background(),
		`INSERT INTO recipe_user (rid, uid, rating) VALUES ($1, $2, $3)
		 ON CONFLICT (rid, uid) DO UPDATE SET rating = EXCLUDED.rating`,
		rid, uid, rating,
	)
	return err
}

func SetNotes(conn *pgxpool.Pool, rid, uid, notes string) error {
	_, err := conn.Exec(context.Background(),
		`INSERT INTO recipe_user (rid, uid, notes) VALUES ($1, $2, $3)
		 ON CONFLICT (rid, uid) DO UPDATE SET notes = EXCLUDED.notes`,
		rid, uid, notes,
	)
	return err
}

func IncrementCommentCount(conn *pgxpool.Pool, rid, uid string) error {
	_, err := conn.Exec(context.Background(),
		`INSERT INTO recipe_user (rid, uid, comment_count) VALUES ($1, $2, 1)
		 ON CONFLICT (rid, uid) DO UPDATE SET comment_count = recipe_user.comment_count + 1`,
		rid, uid,
	)
	return err
}

func IncrementTimesCoooked(conn *pgxpool.Pool, rid, uid string) (*models.RecipeUser, error) {
	_, err := conn.Exec(context.Background(),
		`INSERT INTO recipe_user (rid, uid, times_cooked) VALUES ($1, $2, 1)
		 ON CONFLICT (rid, uid) DO UPDATE SET times_cooked = recipe_user.times_cooked + 1`,
		rid, uid,
	)
	if err != nil {
		return nil, fmt.Errorf("increment times_cooked: %w", err)
	}
	return GetRecipeUser(conn, rid, uid)
}
