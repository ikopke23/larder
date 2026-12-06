package parser

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// FetchAndParse fetches the URL (with the given timeout), attempts JSON-LD
// extraction, and falls back to text heuristics. Returns a ParsedRecipe and
// any fetch/parse error (parse failures are reported as warnings, not errors).
func FetchAndParse(rawURL string, timeout time.Duration) (*ParsedRecipe, error) {
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return nil, fmt.Errorf("URL must start with http:// or https://")
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; recipe-import/1.0)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching URL: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("server returned %d", resp.StatusCode)
	}

	// Limit to 500 KB
	body, err := io.ReadAll(io.LimitReader(resp.Body, 500*1024))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	// Try JSON-LD fast-path
	if jld, ok := extractJSONLD(body); ok {
		return mapJSONLD(jld, body), nil
	}

	// Fall back to text heuristics
	return Parse(htmlToText(body)), nil
}

// extractJSONLD finds the first schema.org/Recipe object in JSON-LD script blocks.
func extractJSONLD(body []byte) (map[string]any, bool) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, false
	}
	var scripts []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "script" {
			for _, a := range n.Attr {
				if a.Key == "type" && strings.Contains(strings.ToLower(a.Val), "application/ld+json") {
					var sb strings.Builder
					for c := n.FirstChild; c != nil; c = c.NextSibling {
						if c.Type == html.TextNode {
							sb.WriteString(c.Data)
						}
					}
					scripts = append(scripts, sb.String())
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	for _, raw := range scripts {
		// Could be an object or array
		var obj map[string]any
		if err := json.Unmarshal([]byte(raw), &obj); err == nil {
			if isRecipeLD(obj) {
				return obj, true
			}
		}
		var arr []map[string]any
		if err := json.Unmarshal([]byte(raw), &arr); err == nil {
			for _, item := range arr {
				if isRecipeLD(item) {
					return item, true
				}
			}
		}
		// Also handle @graph wrapper
		var graph struct {
			Graph []map[string]any `json:"@graph"`
		}
		if err := json.Unmarshal([]byte(raw), &graph); err == nil {
			for _, item := range graph.Graph {
				if isRecipeLD(item) {
					return item, true
				}
			}
		}
	}
	return nil, false
}

func isRecipeLD(obj map[string]any) bool {
	t, _ := obj["@type"].(string)
	return strings.EqualFold(t, "Recipe") ||
		strings.EqualFold(t, "https://schema.org/Recipe") ||
		strings.EqualFold(t, "http://schema.org/Recipe")
}

// mapJSONLD converts a schema.org/Recipe map to a ParsedRecipe.
// It uses text heuristics for any fields not present in the JSON-LD.
func mapJSONLD(data map[string]any, rawHTML []byte) *ParsedRecipe {
	result := &ParsedRecipe{
		Ingredients: []ParsedIngredient{},
		Equipment:   []ParsedEquipment{},
		Sections:    []ParsedSection{},
		Warnings:    []string{},
	}

	if name, ok := data["name"].(string); ok && name != "" {
		result.Name = strings.TrimSpace(name)
	}

	if pt, ok := data["prepTime"].(string); ok {
		result.PrepTime = parseDurationMinutes(pt)
	}
	if ct, ok := data["cookTime"].(string); ok {
		result.CookTime = parseDurationMinutes(ct)
	}

	if yld, ok := data["recipeYield"]; ok {
		switch v := yld.(type) {
		case string:
			result.Servings = extractFirstInt(v)
		case []any:
			for _, item := range v {
				if s, ok := item.(string); ok {
					if n := extractFirstInt(s); n > 0 {
						result.Servings = n
						break
					}
				}
			}
		case float64:
			result.Servings = int(v)
		}
	}

	// Parse ingredients
	if ri, ok := data["recipeIngredient"].([]any); ok {
		for _, item := range ri {
			if s, ok := item.(string); ok {
				s = strings.TrimSpace(s)
				if ing, ok := parseIngredientLine(s, ""); ok {
					result.Ingredients = append(result.Ingredients, ing)
				} else if s != "" {
					// Store as-is with no quantity
					result.Ingredients = append(result.Ingredients, ParsedIngredient{Name: s})
				}
			}
		}
	}

	// Parse instructions
	if ri, ok := data["recipeInstructions"]; ok {
		result.Sections = parseJSONLDInstructions(ri)
	}

	// Run equipment detection over all text
	var allLines []string
	for _, ing := range result.Ingredients {
		allLines = append(allLines, ing.Name)
	}
	for _, sec := range result.Sections {
		allLines = append(allLines, sec.Steps...)
	}
	result.Equipment = detectEquipment(allLines)

	// Backfill missing fields from text heuristics
	textResult := Parse(htmlToText(rawHTML))
	backfillIngredientSections(result.Ingredients, textResult.Ingredients)
	if result.Name == "" {
		result.Name = textResult.Name
		if result.Name == "" {
			result.Warnings = append(result.Warnings, "Could not detect recipe name.")
		}
	}
	if result.PrepTime == 0 && textResult.PrepTime > 0 {
		result.PrepTime = textResult.PrepTime
	}
	if result.CookTime == 0 && textResult.CookTime > 0 {
		result.CookTime = textResult.CookTime
	}
	if result.Servings == 0 {
		result.Servings = textResult.Servings
		if result.Servings == 0 {
			result.Servings = 1
		}
	}

	return result
}

var isoDurationRe = regexp.MustCompile(`(?i)PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?`)
var firstIntRe = regexp.MustCompile(`\d+`)

// parseDurationMinutes converts an ISO 8601 duration string like "PT1H30M" to minutes.
func parseDurationMinutes(s string) int {
	m := isoDurationRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	h, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	return h*60 + min
}

// extractFirstInt returns the first integer found in a string, or 0.
func extractFirstInt(s string) int {
	m := firstIntRe.FindString(s)
	if m == "" {
		return 0
	}
	n, _ := strconv.Atoi(m)
	return n
}

// parseJSONLDInstructions converts recipeInstructions to ParsedSection slice.
func parseJSONLDInstructions(v any) []ParsedSection {
	var sections []ParsedSection

	addSection := func(title string, steps []string) {
		if len(steps) > 0 {
			sections = append(sections, ParsedSection{
				Title:    title,
				Steps:    steps,
				Position: len(sections),
			})
		}
	}

	switch inst := v.(type) {
	case []any:
		var currentTitle string
		var currentSteps []string
		for _, item := range inst {
			switch it := item.(type) {
			case string:
				s := strings.TrimSpace(it)
				if s != "" {
					currentSteps = append(currentSteps, s)
				}
			case map[string]any:
				t, _ := it["@type"].(string)
				text, _ := it["text"].(string)
				name, _ := it["name"].(string)
				text = strings.TrimSpace(text)
				name = strings.TrimSpace(name)

				if strings.EqualFold(t, "HowToSection") {
					addSection(currentTitle, currentSteps)
					currentSteps = nil
					currentTitle = name
					if sub, ok := it["itemListElement"].([]any); ok {
						for _, si := range sub {
							if sm, ok := si.(map[string]any); ok {
								if st, ok := sm["text"].(string); ok && st != "" {
									currentSteps = append(currentSteps, strings.TrimSpace(st))
								}
							}
						}
					}
				} else {
					// HowToStep
					if text != "" {
						currentSteps = append(currentSteps, text)
					} else if name != "" {
						currentSteps = append(currentSteps, name)
					}
				}
			}
		}
		addSection(currentTitle, currentSteps)
	case string:
		// Plain text instructions
		lines := strings.Split(inst, "\n")
		var steps []string
		for _, l := range lines {
			l = strings.TrimSpace(l)
			if l != "" {
				steps = append(steps, l)
			}
		}
		addSection("", steps)
	}

	return sections
}

// htmlToText strips HTML tags and returns readable plain text.
func htmlToText(body []byte) string {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return string(body)
	}

	var sb strings.Builder
	skipTags := map[string]bool{
		"script": true, "style": true, "head": true,
		"nav": true, "footer": true, "aside": true,
		"noscript": true, "svg": true,
	}
	blockTags := map[string]bool{
		"p": true, "br": true, "li": true, "div": true,
		"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
		"tr": true, "dt": true, "dd": true,
	}

	var walk func(*html.Node, bool)
	walk = func(n *html.Node, skip bool) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			if skipTags[tag] {
				return // skip entire subtree
			}
			start := sb.Len()
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, skip)
			}
			// Write headings as "Heading:" so the text parser's colon rule
			// picks up ingredient group names on recipe sites (e.g. WPRM's
			// <h4>For the sauce</h4>) without relying on looser heuristics.
			if isHeadingTag(tag) {
				if text := strings.TrimSpace(sb.String()[start:]); text != "" && !strings.HasSuffix(text, ":") {
					sb.WriteString(":")
				}
			}
			if blockTags[tag] {
				sb.WriteString("\n")
			}
			return
		}
		if n.Type == html.TextNode && !skip {
			sb.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, skip)
		}
	}
	walk(doc, false)

	// Collapse excess whitespace
	text := sb.String()
	// Normalize line endings
	text = strings.ReplaceAll(text, "\r\n", "\n")
	// Collapse runs of blank lines to single blank line
	multiBlank := regexp.MustCompile(`\n{3,}`)
	text = multiBlank.ReplaceAllString(text, "\n\n")
	return strings.TrimSpace(text)
}

func isHeadingTag(tag string) bool {
	return len(tag) == 2 && tag[0] == 'h' && tag[1] >= '1' && tag[1] <= '6'
}

// backfillIngredientSections copies section labels from ingredients found by
// the text heuristics (which can see group headings in the page HTML) onto
// JSON-LD ingredients, which schema.org gives as a flat list with no groups.
//
// Each name is matched to its own queue of positions in source, so repeated
// ingredients (sugar in both the cake and the frosting) take their sections
// in order, an out-of-order item doesn't affect the others, and the work is
// linear even for hostile pages. Sections are only copied when at least half
// of the target names were found, so an unrelated list elsewhere on the page
// can't assign them.
func backfillIngredientSections(target, source []ParsedIngredient) {
	hasSections := false
	positions := make(map[string][]int, len(source))
	for j, s := range source {
		if s.Section != "" {
			hasSections = true
		}
		key := strings.ToLower(strings.TrimSpace(s.Name))
		positions[key] = append(positions[key], j)
	}
	if !hasSections {
		return
	}

	matched := make([]int, len(target))
	found := 0
	for i := range target {
		matched[i] = -1
		key := strings.ToLower(strings.TrimSpace(target[i].Name))
		if q := positions[key]; len(q) > 0 {
			matched[i] = q[0]
			positions[key] = q[1:]
			found++
		}
	}
	if found*2 < len(target) {
		return
	}
	for i, j := range matched {
		if j >= 0 && target[i].Section == "" {
			target[i].Section = source[j].Section
		}
	}
}
