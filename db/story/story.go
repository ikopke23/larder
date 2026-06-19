package story

import (
	"context"
	"errors"
	"fmt"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type scanner interface {
	Scan(dest ...any) error
}

const (
	sqlCreateStory = `
        INSERT INTO story (author_uid, author_name, name, body)
        VALUES ($1, $2, $3, $4)
        RETURNING sid, author_uid, author_name, name, body, is_placeholder, created_at, updated_at`

	sqlGetStory = `
        SELECT sid, author_uid, author_name, name, body, is_placeholder, created_at, updated_at
        FROM story
        WHERE sid = $1`

	sqlListStories = `
        SELECT sid, author_uid, author_name, name, body, is_placeholder, created_at, updated_at
        FROM story
        ORDER BY created_at DESC`

	sqlAssignStoryToRecipe = `
        UPDATE recipe
        SET story_id = $1, disable_story = $2
        WHERE rid = $3`

	sqlListStoriesByUser = `
        SELECT sid, author_uid, author_name, name, body, is_placeholder, created_at, updated_at
        FROM story
        WHERE author_uid = $1
        ORDER BY created_at DESC`

	sqlListStoriesByUserPaged = `
        SELECT sid, author_uid, author_name, name, body, is_placeholder, created_at, updated_at
        FROM story
        WHERE author_uid = $1
        ORDER BY created_at DESC
        LIMIT $2`

	sqlUpdateStory = `
        UPDATE story
        SET name = $1, body = $2, author_name = $3, updated_at = NOW()
        WHERE sid = $4
        RETURNING sid, author_uid, author_name, name, body, is_placeholder, created_at, updated_at`

	sqlDeleteStory = `DELETE FROM story WHERE sid = $1`

	sqlOrphanRecipes = `UPDATE recipe SET story_id = $1 WHERE story_id = $2`

	sqlGetOrCreatePlaceholderStory = `
        INSERT INTO story (author_name, name, body, is_placeholder)
        VALUES ('system', 'Deleted Story', 'The original story for this recipe was deleted. The author needs to assign a new one.', TRUE)
        ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
        RETURNING sid, author_uid, author_name, name, body, is_placeholder, created_at, updated_at`

	sqlGetRandomStory = `
        SELECT sid, author_uid, author_name, name, body, is_placeholder, created_at, updated_at
        FROM story
        WHERE is_placeholder = FALSE AND sid != $1
        ORDER BY random()
        LIMIT 1`

	sqlGetRandomStoryAll = `
        SELECT sid, author_uid, author_name, name, body, is_placeholder, created_at, updated_at
        FROM story
        WHERE is_placeholder = FALSE
        ORDER BY random()
        LIMIT 1`
)

func scanStory(row scanner, s *models.Story) error {
	return row.Scan(&s.SID, &s.AuthorUID, &s.AuthorName, &s.Name, &s.Body, &s.IsPlaceholder, &s.CreatedAt, &s.UpdatedAt)
}

func CreateStory(conn *pgxpool.Pool, authorUID, authorName, name, body string) (*models.Story, error) {
	s := &models.Story{}
	err := scanStory(conn.QueryRow(context.Background(), sqlCreateStory, authorUID, authorName, name, body), s)
	if err != nil {
		return nil, fmt.Errorf("create story: %w", err)
	}
	return s, nil
}

func GetStory(conn *pgxpool.Pool, sid string) (*models.Story, error) {
	s := &models.Story{}
	err := scanStory(conn.QueryRow(context.Background(), sqlGetStory, sid), s)
	if err != nil {
		return nil, fmt.Errorf("get story: %w", err)
	}
	return s, nil
}

func ListStories(conn *pgxpool.Pool) ([]models.Story, error) {
	rows, err := conn.Query(context.Background(), sqlListStories)
	if err != nil {
		return nil, fmt.Errorf("list stories: %w", err)
	}
	defer rows.Close()

	var result []models.Story
	for rows.Next() {
		var s models.Story
		if err := scanStory(rows, &s); err != nil {
			return nil, fmt.Errorf("list stories: scan: %w", err)
		}
		result = append(result, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list stories: iterate: %w", err)
	}
	return result, nil
}

func AssignStoryToRecipe(conn *pgxpool.Pool, recipeID string, storyID *string, disableStory bool) error {
	_, err := conn.Exec(context.Background(), sqlAssignStoryToRecipe, storyID, disableStory, recipeID)
	return err
}

func ListStoriesByUserPaged(conn *pgxpool.Pool, uid string, limit int) ([]models.Story, error) {
	rows, err := conn.Query(context.Background(), sqlListStoriesByUserPaged, uid, limit)
	if err != nil {
		return nil, fmt.Errorf("list stories by user paged: %w", err)
	}
	defer rows.Close()

	var result []models.Story
	for rows.Next() {
		var s models.Story
		if err := scanStory(rows, &s); err != nil {
			return nil, fmt.Errorf("list stories by user paged: scan: %w", err)
		}
		result = append(result, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list stories by user paged: iterate: %w", err)
	}
	return result, nil
}

func ListStoriesByUser(conn *pgxpool.Pool, authorUID string) ([]models.Story, error) {
	rows, err := conn.Query(context.Background(), sqlListStoriesByUser, authorUID)
	if err != nil {
		return nil, fmt.Errorf("list stories by user: %w", err)
	}
	defer rows.Close()

	var result []models.Story
	for rows.Next() {
		var s models.Story
		if err := scanStory(rows, &s); err != nil {
			return nil, fmt.Errorf("list stories by user: scan: %w", err)
		}
		result = append(result, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list stories by user: iterate: %w", err)
	}
	return result, nil
}

func UpdateStory(conn *pgxpool.Pool, sid, name, body, authorName string) (*models.Story, error) {
	s := &models.Story{}
	err := scanStory(conn.QueryRow(context.Background(), sqlUpdateStory, name, body, authorName, sid), s)
	if err != nil {
		return nil, fmt.Errorf("update story: %w", err)
	}
	return s, nil
}

func DeleteStoryWithOrphan(conn *pgxpool.Pool, sid, placeholderSID string) error {
	tx, err := conn.Begin(context.Background())
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(context.Background())

	if _, err := tx.Exec(context.Background(), sqlOrphanRecipes, placeholderSID, sid); err != nil {
		return fmt.Errorf("orphan recipes: %w", err)
	}
	if _, err := tx.Exec(context.Background(), sqlDeleteStory, sid); err != nil {
		return fmt.Errorf("delete story: %w", err)
	}
	return tx.Commit(context.Background())
}

func GetOrCreatePlaceholderStory(conn *pgxpool.Pool) (*models.Story, error) {
	s := &models.Story{}
	err := scanStory(conn.QueryRow(context.Background(), sqlGetOrCreatePlaceholderStory), s)
	if err != nil {
		return nil, fmt.Errorf("get or create placeholder story: %w", err)
	}
	return s, nil
}

func GetRandomStory(conn *pgxpool.Pool, excludeSID string) (*models.Story, error) {
	s := &models.Story{}
	var err error
	if excludeSID == "" {
		err = scanStory(conn.QueryRow(context.Background(), sqlGetRandomStoryAll), s)
	} else {
		err = scanStory(conn.QueryRow(context.Background(), sqlGetRandomStory, excludeSID), s)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get random story: %w", err)
	}
	return s, nil
}
