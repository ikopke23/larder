package story

import (
	"context"
	"fmt"

	"github.com/ikopke23/larder/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	sqlCreateStory = `
        INSERT INTO story (author_name, name, body)
        VALUES ($1, $2, $3)
        RETURNING sid, author_name, name, body, created_at`

	sqlGetStory = `
        SELECT sid, author_name, name, body, created_at
        FROM story
        WHERE sid = $1`

	sqlListStories = `
        SELECT sid, author_name, name, body, created_at
        FROM story
        ORDER BY created_at DESC`

	sqlAssignStoryToRecipe = `
        UPDATE recipe
        SET story_id = $1, disable_story = $2
        WHERE rid = $3`
)

func CreateStory(conn *pgxpool.Pool, authorName, name, body string) (*models.Story, error) {
	s := &models.Story{}
	err := conn.QueryRow(context.Background(), sqlCreateStory, authorName, name, body).
		Scan(&s.SID, &s.AuthorName, &s.Name, &s.Body, &s.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create story: %w", err)
	}
	return s, nil
}

func GetStory(conn *pgxpool.Pool, sid string) (*models.Story, error) {
	s := &models.Story{}
	err := conn.QueryRow(context.Background(), sqlGetStory, sid).
		Scan(&s.SID, &s.AuthorName, &s.Name, &s.Body, &s.CreatedAt)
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
		if err := rows.Scan(&s.SID, &s.AuthorName, &s.Name, &s.Body, &s.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, nil
}

func AssignStoryToRecipe(conn *pgxpool.Pool, recipeID string, storyID *string, disableStory bool) error {
	_, err := conn.Exec(context.Background(), sqlAssignStoryToRecipe, storyID, disableStory, recipeID)
	return err
}
