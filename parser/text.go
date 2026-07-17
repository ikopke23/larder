package parser

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// fractionMap maps Unicode vulgar fraction runes to their decimal values.
var fractionMap = map[rune]float64{
	'½': 0.5, '⅓': 1.0 / 3, '⅔': 2.0 / 3,
	'¼': 0.25, '¾': 0.75,
	'⅛': 0.125, '⅜': 0.375, '⅝': 0.625, '⅞': 0.875,
}

// knownUnits maps unit spellings to their canonical form.
var knownUnits = map[string]string{
	"tsp": "tsp", "teaspoon": "tsp", "teaspoons": "tsp",
	"tbsp": "tbsp", "tablespoon": "tbsp", "tablespoons": "tbsp",
	"cup": "cup", "cups": "cup",
	"oz": "oz", "ounce": "oz", "ounces": "oz",
	"lb": "lb", "lbs": "lb", "pound": "lb", "pounds": "lb",
	"g": "g", "gram": "g", "grams": "g",
	"kg": "kg", "kilogram": "kg", "kilograms": "kg",
	"ml": "ml", "milliliter": "ml", "milliliters": "ml", "millilitre": "ml", "millilitres": "ml",
	"liter": "l", "liters": "l", "litre": "l", "litres": "l",
	"pinch": "pinch", "pinches": "pinch",
	"dash": "dash", "dashes": "dash",
	"clove": "clove", "cloves": "clove",
	"slice": "slice", "slices": "slice",
	"piece": "piece", "pieces": "piece",
	"can": "can", "cans": "can",
	"package": "package", "packages": "package", "pkg": "package",
	"bunch": "bunch", "bunches": "bunch",
	"sprig": "sprig", "sprigs": "sprig",
	"stick": "stick", "sticks": "stick",
	"large": "", "medium": "", "small": "", // size descriptors
}

// unitList is knownUnits keys sorted longest-first for greedy matching.
var unitList []string

// equipKeywords are kitchen tool substrings; multi-word first.
var equipKeywords = []string{
	"baking sheet", "sheet pan", "dutch oven", "cast iron", "roasting pan",
	"cutting board", "food processor", "stand mixer", "hand mixer", "rolling pin",
	"muffin tin", "loaf pan", "cake pan", "slow cooker", "instant pot",
	"pressure cooker", "springform",
	"saucepan", "skillet", "blender", "colander", "strainer", "spatula",
	"mandoline", "thermometer", "steamer", "grater", "peeler", "zester",
	"tongs", "ladle", "whisk", "bowl", "knife", "grill", "oven", "wok",
	"mixer", "pan", "pot",
}

var (
	listPrefixRe    = regexp.MustCompile(`^\s*(?:[-•*●]|\d+[.)]\s*)\s*`)
	quantityLeadRe  = regexp.MustCompile(`^([\d½¼¾⅓⅔⅛⅜⅝⅞]+(?:\s*[/\s]\s*\d+)?)`)
	numberedStepRe  = regexp.MustCompile(`(?i)^\s*(?:step\s+)?\d+[.)]\s+\S`)
	sectionHeaderRe = regexp.MustCompile(`^[^:.!?]{1,70}:\s*$`)
	ingHeaderRe     = regexp.MustCompile(`(?i)^\s*ingredients?\s*:?\s*$`)
	dirHeaderRe     = regexp.MustCompile(`(?i)^\s*(?:directions?|instructions?|method|preparation|steps?|how to (?:make|prepare|cook))\s*:?\s*$`)
	equipHeaderRe   = regexp.MustCompile(`(?i)^\s*(?:equipment|tools?|you(?:'ll)? need)\s*:?\s*$`)
	metaPrepRe      = regexp.MustCompile(`(?i)prep(?:\s*time)?\s*:?\s*(\d+)\s*(min(?:utes?)?|hr?s?|hours?)`)
	metaCookRe      = regexp.MustCompile(`(?i)cook(?:ing)?(?:\s*time)?\s*:?\s*(\d+)\s*(min(?:utes?)?|hr?s?|hours?)`)
	metaTotalRe     = regexp.MustCompile(`(?i)total(?:\s*time)?\s*:?\s*(\d+)\s*(min(?:utes?)?|hr?s?|hours?)`)
	metaServingsRe  = regexp.MustCompile(`(?i)(?:serves?|makes?|yields?|portions?)\s*:?\s*(\d+)`)
	parenAltRe      = regexp.MustCompile(`\([^)]{0,30}\)`)
)

func init() {
	for k := range knownUnits {
		unitList = append(unitList, k)
	}
	sort.Slice(unitList, func(i, j int) bool {
		return len(unitList[i]) > len(unitList[j])
	})
}

// Parse applies heuristic parsing to plain text and returns a ParsedRecipe.
// Always returns a non-nil result; partial data is returned with warnings.
func Parse(text string) *ParsedRecipe {
	result := &ParsedRecipe{
		Ingredients: []ParsedIngredient{},
		Equipment:   []ParsedEquipment{},
		Sections:    []ParsedSection{},
		Warnings:    []string{},
	}

	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	name, nameOK := detectName(lines)
	if nameOK {
		result.Name = name
	} else {
		result.Warnings = append(result.Warnings, "Could not detect recipe name.")
	}

	result.PrepTime, result.CookTime, result.Servings = detectMetadata(text)
	if result.PrepTime == 0 {
		result.Warnings = append(result.Warnings, "Could not detect prep time — defaulted to 0.")
	}
	if result.CookTime == 0 {
		result.Warnings = append(result.Warnings, "Could not detect cook time — defaulted to 0.")
	}
	if result.Servings == 0 {
		result.Servings = 1
		result.Warnings = append(result.Warnings, "Could not detect servings — defaulted to 1.")
	}

	ings, secs := parseBlocks(lines)
	if ings != nil {
		result.Ingredients = ings
	}
	if secs != nil {
		result.Sections = secs
	}
	equip := detectEquipment(lines)
	if equip != nil {
		result.Equipment = equip
	}

	if len(result.Ingredients) == 0 {
		result.Warnings = append(result.Warnings, "Could not detect ingredients.")
	}
	hasSteps := false
	for _, sec := range result.Sections {
		if len(sec.Steps) > 0 {
			hasSteps = true
			break
		}
	}
	if !hasSteps {
		result.Warnings = append(result.Warnings, "Could not detect steps.")
	}

	return result
}

// parseQuantity converts a quantity string (may contain unicode fractions and
// slash fractions) to float64.
func parseQuantity(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	total := 0.0
	var ascii strings.Builder
	for _, r := range s {
		if v, ok := fractionMap[r]; ok {
			total += v
		} else {
			ascii.WriteRune(r)
		}
	}
	for _, part := range strings.Fields(ascii.String()) {
		if strings.Contains(part, "/") {
			sub := strings.SplitN(part, "/", 2)
			if len(sub) == 2 {
				num, _ := strconv.ParseFloat(strings.TrimSpace(sub[0]), 64)
				den, _ := strconv.ParseFloat(strings.TrimSpace(sub[1]), 64)
				if den != 0 {
					total += num / den
				}
			}
		} else {
			v, err := strconv.ParseFloat(part, 64)
			if err == nil {
				total += v
			}
		}
	}
	return total
}

// matchUnit tries to match a known unit at the start of s (case-insensitive).
// Returns (canonicalUnit, remainder). If no unit matched, returns ("", s).
func matchUnit(s string) (string, string) {
	lower := strings.ToLower(s)
	for _, u := range unitList {
		if strings.HasPrefix(lower, u) {
			rest := s[len(u):]
			// Unit must be followed by whitespace, comma, or end of string
			if rest == "" || rest[0] == ' ' || rest[0] == ',' || rest[0] == '\t' {
				canonical := knownUnits[u]
				return canonical, strings.TrimLeft(rest, " \t,")
			}
		}
	}
	return "", s
}

// parseIngredientLine attempts to parse a single line as an ingredient.
// Returns (ing, true) on success.
func parseIngredientLine(rawLine, section string) (ParsedIngredient, bool) {
	line := listPrefixRe.ReplaceAllString(rawLine, "")
	line = strings.TrimSpace(line)
	if line == "" {
		return ParsedIngredient{}, false
	}

	// Must start with a quantity
	qMatch := quantityLeadRe.FindString(line)
	if qMatch == "" {
		return ParsedIngredient{}, false
	}

	qty := parseQuantity(qMatch)
	rest := strings.TrimSpace(line[len(qMatch):])

	// Try to match a unit
	unit, rest := matchUnit(rest)
	// Strip leading "of "
	if strings.HasPrefix(strings.ToLower(rest), "of ") {
		rest = strings.TrimSpace(rest[3:])
	}

	// Remove parenthetical alternate measurements like "(2 sticks)"
	rest = parenAltRe.ReplaceAllString(rest, "")
	rest = strings.TrimSpace(rest)
	// Clean trailing comma/semicolon
	rest = strings.TrimRight(rest, ",;")
	rest = strings.TrimSpace(rest)

	if rest == "" {
		return ParsedIngredient{}, false
	}

	return ParsedIngredient{
		Name:     rest,
		Quantity: qty,
		Unit:     unit,
		Section:  section,
	}, true
}

// ParseMeasuredIngredient converts a separate measure + name pair — the shape
// used by sources like TheMealDB, where "3/4 cup" and "soy sauce" arrive in
// different fields — into a ParsedIngredient. It reuses the same quantity/unit
// heuristics as line parsing by re-joining the two halves. When the measure
// isn't a parseable leading quantity (blank, or free text like "to taste"), it
// falls back to a name-only ingredient, preserving the raw measure as the unit
// so nothing is silently dropped. Returns false only when name is empty.
func ParseMeasuredIngredient(measure, name string) (ParsedIngredient, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return ParsedIngredient{}, false
	}
	measure = strings.TrimSpace(measure)
	if measure != "" {
		if ing, ok := parseIngredientLine(measure+" "+name, ""); ok {
			return ing, true
		}
	}
	return ParsedIngredient{Name: name, Unit: measure}, true
}

// looksLikeIngredient returns true if a line looks like an ingredient entry.
func looksLikeIngredient(line string) bool {
	s := listPrefixRe.ReplaceAllString(line, "")
	s = strings.TrimSpace(s)
	return quantityLeadRe.MatchString(s)
}

// looksLikeStep returns true if a line looks like a step entry.
func looksLikeStep(line string) bool {
	return numberedStepRe.MatchString(line) && len(strings.TrimSpace(line)) > 10
}

// extractStepText strips the leading number/prefix from a step line.
func extractStepText(line string) string {
	re := regexp.MustCompile(`(?i)^\s*(?:step\s+)?\d+[.):\s]\s*`)
	return strings.TrimSpace(re.ReplaceAllString(line, ""))
}

// isSectionHeader returns (headerText, true) if line looks like a section header.
func isSectionHeader(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if !sectionHeaderRe.MatchString(trimmed) {
		return "", false
	}
	if numberedStepRe.MatchString(trimmed) {
		return "", false
	}
	// Strip trailing colon
	text := strings.TrimSuffix(trimmed, ":")
	text = strings.TrimSpace(text)
	return text, true
}

// parseBlocks runs the main state-machine over lines and extracts
// ingredients and step sections.
func parseBlocks(lines []string) ([]ParsedIngredient, []ParsedSection) {
	const (
		statePreamble    = "preamble"
		stateIngredients = "ingredients"
		stateSteps       = "steps"
		stateEquipment   = "equipment"
	)

	state := statePreamble
	ingSection := ""
	stepSectionTitle := ""
	var ingredients []ParsedIngredient
	var sections []ParsedSection
	var currentSteps []string

	flushSteps := func() {
		if len(currentSteps) > 0 {
			sections = append(sections, ParsedSection{
				Title:    stepSectionTitle,
				Steps:    currentSteps,
				Position: len(sections),
			})
			currentSteps = nil
			stepSectionTitle = ""
		}
	}

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)

		if line == "" {
			continue
		}

		// Check for explicit major headers first
		if ingHeaderRe.MatchString(line) {
			flushSteps()
			state = stateIngredients
			ingSection = ""
			continue
		}
		if dirHeaderRe.MatchString(line) {
			flushSteps()
			state = stateSteps
			stepSectionTitle = ""
			continue
		}
		if equipHeaderRe.MatchString(line) {
			state = stateEquipment
			continue
		}

		headerText, isHeader := isSectionHeader(line)

		switch state {
		case stateIngredients:
			if isHeader {
				// Sub-section header within ingredients (e.g. "For the sauce:")
				ingSection = headerText
				continue
			}
			if ing, ok := parseIngredientLine(line, ingSection); ok {
				ingredients = append(ingredients, ing)
			}

		case stateSteps:
			if isHeader {
				// New step section
				flushSteps()
				stepSectionTitle = headerText
				continue
			}
			if looksLikeStep(line) {
				currentSteps = append(currentSteps, extractStepText(line))
			} else if len(currentSteps) > 0 || (state == stateSteps && !looksLikeIngredient(line)) {
				// Unnumbered paragraph after a direction header or other steps
				if len(line) > 15 {
					currentSteps = append(currentSteps, line)
				}
			}

		case stateEquipment:
			// Equipment items are just consumed here (detectEquipment handles them separately)
			if isHeader {
				// End of equipment block if new major section starts
				state = statePreamble
			}

		default: // preamble / unknown
			if looksLikeIngredient(line) {
				state = stateIngredients
				if ing, ok := parseIngredientLine(line, ""); ok {
					ingredients = append(ingredients, ing)
				}
			} else if looksLikeStep(line) {
				state = stateSteps
				currentSteps = append(currentSteps, extractStepText(line))
			} else if isHeader && len(ingredients) > 0 {
				// After we've collected some ingredients, a header likely starts steps
				flushSteps()
				state = stateSteps
				stepSectionTitle = headerText
			}
		}
	}

	flushSteps()
	return ingredients, sections
}

// detectName returns the first short line that doesn't look like an ingredient
// or step, treating it as the recipe title.
func detectName(lines []string) (string, bool) {
	for i, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || len(line) > 100 {
			continue
		}
		if i > 10 { // name is near the top
			break
		}
		// Skip lines that look like metadata
		if metaPrepRe.MatchString(line) || metaCookRe.MatchString(line) || metaServingsRe.MatchString(line) {
			continue
		}
		// Skip ingredient or step lines
		if looksLikeIngredient(line) || looksLikeStep(line) {
			continue
		}
		// Skip major headers
		if ingHeaderRe.MatchString(line) || dirHeaderRe.MatchString(line) {
			continue
		}
		return line, true
	}
	return "", false
}

// toMinutes converts a matched number + time unit to an integer number of minutes.
func toMinutes(numStr, unitStr string) int {
	n, _ := strconv.Atoi(numStr)
	u := strings.ToLower(unitStr)
	if strings.HasPrefix(u, "h") {
		return n * 60
	}
	return n
}

// detectMetadata searches text for prep time, cook time, and servings patterns.
func detectMetadata(text string) (prepTime, cookTime, servings int) {
	if m := metaPrepRe.FindStringSubmatch(text); len(m) == 3 {
		prepTime = toMinutes(m[1], m[2])
	}
	if m := metaCookRe.FindStringSubmatch(text); len(m) == 3 {
		cookTime = toMinutes(m[1], m[2])
	}
	// Fall back to total time if no explicit cook time
	if cookTime == 0 {
		if m := metaTotalRe.FindStringSubmatch(text); len(m) == 3 {
			total := toMinutes(m[1], m[2])
			cookTime = total - prepTime
			if cookTime < 0 {
				cookTime = total
			}
		}
	}
	if m := metaServingsRe.FindStringSubmatch(text); len(m) == 2 {
		servings, _ = strconv.Atoi(m[1])
	}
	return
}

// detectEquipment scans all lines for equipment keyword matches and
// no-quantity list items, returning a deduplicated equipment list.
func detectEquipment(lines []string) []ParsedEquipment {
	seen := map[string]bool{}
	var result []ParsedEquipment

	inEquipBlock := false

	add := func(name string) {
		key := strings.ToLower(name)
		if !seen[key] {
			seen[key] = true
			result = append(result, ParsedEquipment{Name: name})
		}
	}

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}

		if equipHeaderRe.MatchString(line) {
			inEquipBlock = true
			continue
		}
		// Major section headers end the equipment block
		if ingHeaderRe.MatchString(line) || dirHeaderRe.MatchString(line) {
			inEquipBlock = false
			continue
		}

		lower := strings.ToLower(line)
		stripped := strings.TrimSpace(listPrefixRe.ReplaceAllString(line, ""))

		if inEquipBlock {
			add(stripped)
			continue
		}

		// Keyword match on any line
		for _, kw := range equipKeywords {
			if strings.Contains(lower, kw) {
				add(stripped)
				break
			}
		}
	}

	return result
}
