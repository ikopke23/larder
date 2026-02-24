package photo

import (
	"context"
	"fmt"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	sqlAddPhoto = `
        INSERT INTO recipe_photo (rid, name, link)
        VALUES ($1, $2, $3)
        RETURNING pid, rid, name, link, uploaded_at`

	sqlListPhotosForRecipe = `
        SELECT pid, rid, name, link, uploaded_at
        FROM recipe_photo WHERE rid = $1 ORDER BY uploaded_at ASC`
)

func AddPhoto(conn *pgxpool.Pool, rid, name, link string) (*models.RecipePhoto, error) {
	p := &models.RecipePhoto{}
	err := conn.QueryRow(context.Background(), sqlAddPhoto,
		rid, name, link,
	).Scan(&p.PID, &p.RID, &p.Name, &p.Link, &p.UploadedAt)
	if err != nil {
		return nil, fmt.Errorf("add photo: %w", err)
	}
	return p, nil
}

func ListPhotosForRecipe(conn *pgxpool.Pool, rid string) ([]models.RecipePhoto, error) {
	rows, err := conn.Query(context.Background(), sqlListPhotosForRecipe, rid)
	if err != nil {
		return nil, fmt.Errorf("list photos: %w", err)
	}
	defer rows.Close()

	var photos []models.RecipePhoto
	for rows.Next() {
		var p models.RecipePhoto
		if err := rows.Scan(&p.PID, &p.RID, &p.Name, &p.Link, &p.UploadedAt); err != nil {
			return nil, err
		}
		photos = append(photos, p)
	}
	return photos, nil
}
