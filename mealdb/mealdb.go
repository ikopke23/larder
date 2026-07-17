// Package mealdb is a client and mapper for TheMealDB (https://www.themealdb.com),
// a free recipe API. It fetches the catalog via the documented two-pass crawl —
// list meal IDs per category, then look up each meal in full — and maps the
// result into larder's parser.ParsedRecipe shape for ingestion.
package mealdb

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ikopke23/larder/parser"
)

// SourceName is the provenance tag stored on recipes imported from TheMealDB.
// It is used as the `source` half of the (source, external_id) dedupe key.
const SourceName = "themealdb"

// DefaultBaseURL is the free/test tier. The trailing slash matters.
const DefaultBaseURL = "https://www.themealdb.com/api/json/v1/1/"

// Category is a crawl seed. TheMealDB has no "list everything" endpoint, so we
// enumerate categories and pull each one's meals.
type Category struct {
	ID   string `json:"idCategory"`
	Name string `json:"strCategory"`
}

// MealIngredient is one ingredient line as TheMealDB stores it: the name and
// its free-text measure are separate fields.
type MealIngredient struct {
	Name    string
	Measure string
}

// Meal is a fully looked-up recipe. Fields TheMealDB has no home for in
// larder's schema (thumbnail, area, youtube, tags) are kept here for callers
// that want them but are not required by the mapper.
type Meal struct {
	ID           string
	Name         string
	Category     string
	Area         string
	Instructions string
	Thumb        string
	Youtube      string
	Source       string
	Tags         string
	Ingredients  []MealIngredient
}

// Client talks to TheMealDB. It throttles requests with a fixed minimum delay
// to stay a polite guest on the free tier.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	// Delay is the minimum pause before each request. Zero means no throttle.
	Delay time.Duration
}

// NewClient returns a Client against the free tier with sensible defaults.
func NewClient() *Client {
	return &Client{
		BaseURL: DefaultBaseURL,
		HTTP:    &http.Client{Timeout: 15 * time.Second},
		Delay:   250 * time.Millisecond,
	}
}

// getJSON fetches url and decodes the body into v. It sleeps Delay first so
// that a sequential crawl paces itself without any caller bookkeeping.
func (c *Client) getJSON(ctx context.Context, url string, v any) error {
	if c.Delay > 0 {
		select {
		case <-time.After(c.Delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("User-Agent", "larder-mealdb-import/1.0")
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("fetching %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s: server returned %d", url, resp.StatusCode)
	}

	// Cap the body to guard against a runaway response (largest real payloads
	// here are a few tens of KB).
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return fmt.Errorf("reading %s: %w", url, err)
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("decoding %s: %w", url, err)
	}
	return nil
}

// Categories returns the crawl seed list.
func (c *Client) Categories(ctx context.Context) ([]Category, error) {
	var resp struct {
		Categories []Category `json:"categories"`
	}
	if err := c.getJSON(ctx, c.BaseURL+"categories.php", &resp); err != nil {
		return nil, err
	}
	return resp.Categories, nil
}

// MealIDsByCategory returns the meal IDs in a category. The filter endpoint
// returns id+name+thumbnail only; the full recipe needs a separate lookup.
func (c *Client) MealIDsByCategory(ctx context.Context, category string) ([]string, error) {
	// A no-match category yields {"meals": null}, so Meals stays nil and we
	// return an empty slice rather than erroring.
	var resp struct {
		Meals []struct {
			ID string `json:"idMeal"`
		} `json:"meals"`
	}
	reqURL := c.BaseURL + "filter.php?c=" + url.QueryEscape(category)
	if err := c.getJSON(ctx, reqURL, &resp); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(resp.Meals))
	for _, m := range resp.Meals {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	return ids, nil
}

// Meal looks up a full recipe by ID. It returns (nil, nil) when TheMealDB has
// no such meal ({"meals": null}), which callers treat as a skip, not an error.
func (c *Client) Meal(ctx context.Context, id string) (*Meal, error) {
	// Decode into map[string]string rather than a 40-field struct: TheMealDB
	// leaves unused ingredient/measure slots as EITHER "" or JSON null, and
	// decoding null into a string element yields "" — so both quirks collapse
	// to a single empty-string case here, no per-field null checks needed.
	var resp struct {
		Meals []map[string]string `json:"meals"`
	}
	reqURL := c.BaseURL + "lookup.php?i=" + url.QueryEscape(id)
	if err := c.getJSON(ctx, reqURL, &resp); err != nil {
		return nil, err
	}
	if len(resp.Meals) == 0 {
		return nil, nil
	}
	return mealFromMap(resp.Meals[0]), nil
}

// mealFromMap builds a typed Meal from a raw TheMealDB meal object, walking the
// 20 flat strIngredientN/strMeasureN slots and stopping at each empty name.
func mealFromMap(m map[string]string) *Meal {
	meal := &Meal{
		ID:           strings.TrimSpace(m["idMeal"]),
		Name:         strings.TrimSpace(m["strMeal"]),
		Category:     strings.TrimSpace(m["strCategory"]),
		Area:         strings.TrimSpace(m["strArea"]),
		Instructions: m["strInstructions"],
		Thumb:        strings.TrimSpace(m["strMealThumb"]),
		Youtube:      strings.TrimSpace(m["strYoutube"]),
		Source:       strings.TrimSpace(m["strSource"]),
		Tags:         strings.TrimSpace(m["strTags"]),
	}
	for i := 1; i <= 20; i++ {
		name := strings.TrimSpace(m[fmt.Sprintf("strIngredient%d", i)])
		if name == "" {
			continue
		}
		measure := strings.TrimSpace(m[fmt.Sprintf("strMeasure%d", i)])
		meal.Ingredients = append(meal.Ingredients, MealIngredient{Name: name, Measure: measure})
	}
	return meal
}

// ToParsedRecipe maps a Meal into larder's ParsedRecipe. TheMealDB carries no
// prep/cook/servings, so those default (servings to 1, matching the URL
// importer's floor). Instructions become a single untitled section.
func ToParsedRecipe(m *Meal) parser.ParsedRecipe {
	pr := parser.ParsedRecipe{
		Name:        m.Name,
		Servings:    1,
		Ingredients: []parser.ParsedIngredient{},
		Equipment:   []parser.ParsedEquipment{},
		Sections:    []parser.ParsedSection{},
		Warnings:    []string{},
	}

	for _, ing := range m.Ingredients {
		if pi, ok := parser.ParseMeasuredIngredient(ing.Measure, ing.Name); ok {
			pr.Ingredients = append(pr.Ingredients, pi)
		}
	}

	if steps := splitInstructions(m.Instructions); len(steps) > 0 {
		pr.Sections = append(pr.Sections, parser.ParsedSection{
			Title:    "",
			Steps:    steps,
			Position: 0,
		})
	}

	return pr
}

// splitInstructions breaks TheMealDB's single instruction blob into steps on
// line boundaries, normalizing CRLF/CR and dropping blank lines.
func splitInstructions(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	var steps []string
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			steps = append(steps, t)
		}
	}
	return steps
}
