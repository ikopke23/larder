package parser

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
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
	mdHeadingRe     = regexp.MustCompile(`^#{1,6}\s+`)
	boldWrapRe      = regexp.MustCompile(`^(\*\*|__)(.+?)(\*\*|__)(:?)$`)
	forHeaderRe     = regexp.MustCompile(`(?i)^for\s+(?:the\s+|a\s+|an\s+)?\S`)
	hasDigitRe      = regexp.MustCompile(`\d`)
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

	ings, secs := parseBlocks(lines, result.Name)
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

// maxUnquantifiedWords caps how long a quantity-less line can be and still
// count as an ingredient ("fresh basil", "salt and pepper, to taste"). Longer
// lines are almost always notes or prose.
const maxUnquantifiedWords = 6

// parseUnquantifiedIngredient accepts a short line with no leading quantity as
// a name-only ingredient. It is only used inside an explicit ingredients block,
// where such lines are real ingredients, not prose. Without it,
// "fresh basil" or "salt, to taste" were silently dropped on import.
// Decorated lines (*optional*, **Note**) and anything that reads like a note
// or a sentence are skipped.
func parseUnquantifiedIngredient(rawLine, section string) (ParsedIngredient, bool) {
	// Check emphasis before stripping list bullets: "*optional*" would otherwise
	// lose its leading "*" as a bullet and come through as "optional*".
	raw := strings.TrimSpace(rawLine)
	if _, decorated := stripDecoration(raw); decorated || strings.HasSuffix(raw, "*") || strings.HasSuffix(raw, "_") {
		return ParsedIngredient{}, false
	}
	line := strings.TrimSpace(listPrefixRe.ReplaceAllString(raw, ""))
	if line == "" {
		return ParsedIngredient{}, false
	}
	if strings.ContainsAny(line[:1], "*_([") || strings.Contains(line, ":") ||
		strings.HasSuffix(line, ".") || looksLikeStep(line) {
		return ParsedIngredient{}, false
	}
	name := strings.TrimSpace(parenAltRe.ReplaceAllString(line, ""))
	name = strings.TrimSpace(strings.TrimRight(name, ",;"))
	if name == "" || len(strings.Fields(name)) > maxUnquantifiedWords {
		return ParsedIngredient{}, false
	}
	return ParsedIngredient{Name: name, Section: section}, true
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

// stripDecoration removes markdown heading markers and bold wrapping from a
// line, e.g. "## For the sauce" or "**Dough:**". It reports whether any
// decoration was present, which is itself a strong signal of a header.
// Single-asterisk/underscore italics are left alone: recipes use them for
// notes ("*optional*", "_to serve_") far more often than for headings.
func stripDecoration(line string) (string, bool) {
	s := strings.TrimSpace(line)
	decorated := false
	if loc := mdHeadingRe.FindStringIndex(s); loc != nil {
		s = strings.TrimSpace(s[loc[1]:])
		s = strings.TrimSpace(strings.TrimRight(s, "#"))
		decorated = true
	}
	if m := boldWrapRe.FindStringSubmatch(s); m != nil && m[1] == m[3] {
		s = strings.TrimSpace(m[2]) + m[4]
		decorated = true
	}
	return s, decorated
}

// prevNonEmpty returns the index of the closest non-blank line before i, or -1.
func prevNonEmpty(lines []string, i int) int {
	for j := i - 1; j >= 0; j-- {
		if strings.TrimSpace(lines[j]) != "" {
			return j
		}
	}
	return -1
}

// isSectionHeader returns (headerText, true) if line looks like a section
// header on its own: it ends in a colon ("For the sauce:", "Topping:"), or it
// is a markdown heading / bold line ("## Sauce", "**Dough**") that reads like
// a short title rather than a note. See detectSectionHeader for the
// context-aware rules.
func isSectionHeader(line string) (string, bool) {
	cleaned, decorated := stripDecoration(line)
	if cleaned == "" || looksLikeIngredient(cleaned) || numberedStepRe.MatchString(cleaned) {
		return "", false
	}
	text := strings.TrimSpace(strings.TrimSuffix(cleaned, ":"))
	if text == "" {
		return "", false
	}
	if sectionHeaderRe.MatchString(cleaned) {
		return text, true
	}
	if decorated && len(text) <= 70 && len(strings.Fields(text)) <= 8 &&
		!strings.ContainsAny(text, ":.!?,;") {
		return text, true
	}
	return "", false
}

// detectSectionHeader extends isSectionHeader with two contextual rules.
//
// Outside the directions, "For the sauce" without a colon is a header if it
// is short and has no punctuation (so "For serving: lemon wedges" isn't). In
// the directions, prose like "For best results use fresh herbs" is common, so
// there it needs a colon like any other header.
//
// A bare title like "Crust" or "Sauce" (short, capitalised, no digits or
// trailing punctuation) is a header only when it is set off by a blank line
// and sits directly above content of the expected kind. In the ingredients it
// must also come after an ingredient, i.e. it separates two groups. Those
// conditions keep unquantified items ("Salt", "Olive oil") from becoming
// headers in double-spaced lists or at the top of a list.
func detectSectionHeader(lines []string, i int, expectSteps bool) (string, bool) {
	if text, ok := isSectionHeader(lines[i]); ok {
		return text, true
	}
	text := strings.TrimSpace(lines[i])
	if text == "" || looksLikeIngredient(text) {
		return "", false
	}
	if !expectSteps && forHeaderRe.MatchString(text) && len(strings.Fields(text)) <= 6 &&
		!strings.ContainsAny(text, ":.!?,;") {
		return text, true
	}

	if len(text) > 40 || len(strings.Fields(text)) > 5 || hasDigitRe.MatchString(text) {
		return "", false
	}
	if !unicode.IsUpper([]rune(text)[0]) || strings.ContainsAny(text[len(text)-1:], ".!?,;:") {
		return "", false
	}
	if i == 0 || strings.TrimSpace(lines[i-1]) != "" || i+1 >= len(lines) {
		return "", false
	}
	next := lines[i+1]
	if expectSteps {
		if looksLikeStep(next) {
			return text, true
		}
		return "", false
	}
	prev := prevNonEmpty(lines, i)
	if looksLikeIngredient(next) && prev >= 0 && looksLikeIngredient(lines[prev]) {
		return text, true
	}
	return "", false
}

// parseBlocks runs the main state-machine over lines and extracts
// ingredients and step sections. name is the detected recipe title, which is
// never treated as a section header.
func parseBlocks(lines []string, name string) ([]ParsedIngredient, []ParsedSection) {
	const (
		statePreamble    = "preamble"
		stateIngredients = "ingredients"
		stateSteps       = "steps"
		stateEquipment   = "equipment"
	)

	state := statePreamble
	ingSection := ""
	// A header seen before any ingredients (and before an explicit
	// "Ingredients" header), held until we know ingredients follow it.
	pendingIngSection := ""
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

	for i, rawLine := range lines {
		line := strings.TrimSpace(rawLine)

		if line == "" {
			continue
		}

		// Check for explicit major headers first (also in "## Ingredients" form)
		major, _ := stripDecoration(line)
		if ingHeaderRe.MatchString(major) {
			flushSteps()
			state = stateIngredients
			ingSection = ""
			continue
		}
		if dirHeaderRe.MatchString(major) {
			flushSteps()
			state = stateSteps
			stepSectionTitle = ""
			continue
		}
		if equipHeaderRe.MatchString(major) {
			state = stateEquipment
			continue
		}

		headerText, isHeader := detectSectionHeader(lines, i, state == stateSteps)
		if isHeader && name != "" && strings.EqualFold(headerText, name) {
			isHeader = false
		}

		switch state {
		case stateIngredients:
			if isHeader {
				// Sub-section header within ingredients (e.g. "For the sauce:")
				ingSection = headerText
				continue
			}
			if ing, ok := parseIngredientLine(line, ingSection); ok {
				ingredients = append(ingredients, ing)
			} else if len(ingredients) > 0 {
				// Only once the list has started: a bare line at the very top
				// ("Crust" vs "Olive oil") is ambiguous, so it is left alone.
				if ing, ok := parseUnquantifiedIngredient(line, ingSection); ok {
					ingredients = append(ingredients, ing)
				}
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
				// End of equipment block. The header introduces whatever comes
				// next: the first ingredient group, or (once ingredients have
				// been seen) a step section.
				if len(ingredients) == 0 {
					state = statePreamble
					pendingIngSection = headerText
				} else {
					state = stateSteps
					stepSectionTitle = headerText
				}
			}

		default: // preamble / unknown
			if looksLikeIngredient(line) {
				state = stateIngredients
				ingSection = pendingIngSection
				pendingIngSection = ""
				if ing, ok := parseIngredientLine(line, ingSection); ok {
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
			} else if isHeader {
				pendingIngSection = headerText
			} else {
				// Intervening prose (description, notes) — the header wasn't for ingredients
				pendingIngSection = ""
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
		cleaned, _ := stripDecoration(line)
		if ingHeaderRe.MatchString(cleaned) || dirHeaderRe.MatchString(cleaned) {
			continue
		}
		name := strings.TrimSpace(strings.TrimSuffix(cleaned, ":"))
		if name == "" {
			continue
		}
		return name, true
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
