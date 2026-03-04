package comment

import (
	"context"
	"fmt"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

func CreateComment(conn *pgxpool.Pool, recipeUID, authorUID, body string, parentCID *string) (*models.Comment, error) {
	c := &models.Comment{}
	err := conn.QueryRow(context.Background(),
		`INSERT INTO comment (recipe_uid, author_uid, body, parent_cid)
		 VALUES ($1, $2, $3, $4)
		 RETURNING cid, recipe_uid, author_uid, body, parent_cid, hidden, created_at`,
		recipeUID, authorUID, body, parentCID,
	).Scan(&c.CID, &c.RecipeUID, &c.AuthorUID, &c.Body, &c.ParentCID, &c.Hidden, &c.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create comment: %w", err)
	}
	return c, nil
}

func ListCommentsByRecipe(conn *pgxpool.Pool, recipeUID string, offset, limit int) ([]models.Comment, int, error) {
	var total int
	err := conn.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM comment WHERE recipe_uid = $1 AND parent_cid IS NULL AND hidden = FALSE`,
		recipeUID,
	).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count comments: %w", err)
	}

	rows, err := conn.Query(context.Background(),
		`SELECT c.cid, c.recipe_uid, c.author_uid, u.username, c.body, c.parent_cid, c.hidden, c.created_at
		 FROM comment c
		 JOIN users u ON u.uid = c.author_uid
		 WHERE c.recipe_uid = $1 AND c.parent_cid IS NULL AND c.hidden = FALSE
		 ORDER BY c.created_at ASC
		 LIMIT $2 OFFSET $3`,
		recipeUID, limit, offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("list comments: %w", err)
	}
	defer rows.Close()

	var comments []models.Comment
	for rows.Next() {
		var c models.Comment
		if err := rows.Scan(&c.CID, &c.RecipeUID, &c.AuthorUID, &c.AuthorUsername, &c.Body, &c.ParentCID, &c.Hidden, &c.CreatedAt); err != nil {
			return nil, 0, err
		}
		comments = append(comments, c)
	}
	return comments, total, nil
}

func GetReplies(conn *pgxpool.Pool, parentCID string) ([]models.Comment, error) {
	rows, err := conn.Query(context.Background(),
		`SELECT c.cid, c.recipe_uid, c.author_uid, u.username, c.body, c.parent_cid, c.hidden, c.created_at
		 FROM comment c
		 JOIN users u ON u.uid = c.author_uid
		 WHERE c.parent_cid = $1 AND c.hidden = FALSE
		 ORDER BY c.created_at ASC`,
		parentCID,
	)
	if err != nil {
		return nil, fmt.Errorf("get replies: %w", err)
	}
	defer rows.Close()

	var replies []models.Comment
	for rows.Next() {
		var c models.Comment
		if err := rows.Scan(&c.CID, &c.RecipeUID, &c.AuthorUID, &c.AuthorUsername, &c.Body, &c.ParentCID, &c.Hidden, &c.CreatedAt); err != nil {
			return nil, err
		}
		replies = append(replies, c)
	}
	return replies, nil
}

func GetComment(conn *pgxpool.Pool, cid string) (*models.Comment, error) {
	c := &models.Comment{}
	err := conn.QueryRow(context.Background(),
		`SELECT c.cid, c.recipe_uid, c.author_uid, u.username, c.body, c.parent_cid, c.hidden, c.created_at
		 FROM comment c
		 JOIN users u ON u.uid = c.author_uid
		 WHERE c.cid = $1`,
		cid,
	).Scan(&c.CID, &c.RecipeUID, &c.AuthorUID, &c.AuthorUsername, &c.Body, &c.ParentCID, &c.Hidden, &c.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get comment: %w", err)
	}
	return c, nil
}

func DeleteComment(conn *pgxpool.Pool, cid string) error {
	_, err := conn.Exec(context.Background(), `DELETE FROM comment WHERE cid = $1`, cid)
	return err
}

func SetHidden(conn *pgxpool.Pool, cid string, hidden bool) error {
	_, err := conn.Exec(context.Background(), `UPDATE comment SET hidden = $1 WHERE cid = $2`, hidden, cid)
	return err
}

func CountComments(conn *pgxpool.Pool, recipeUID string) (int, error) {
	var total int
	err := conn.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM comment WHERE recipe_uid = $1 AND parent_cid IS NULL AND hidden = FALSE`,
		recipeUID,
	).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("count comments: %w", err)
	}
	return total, nil
}
