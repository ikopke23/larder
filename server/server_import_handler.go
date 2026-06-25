package server

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/ikopke23/larder/parser"
)

var (
	urlRateMu  sync.Mutex
	urlRateMap = make(map[string][]time.Time)
)

// allowURLFetch returns true if uid has fewer than 20 URL fetch import
// requests in the past hour and records this attempt if allowed.
func allowURLFetch(uid string) bool {
	urlRateMu.Lock()
	defer urlRateMu.Unlock()
	now := time.Now()
	cutoff := now.Add(-time.Hour)
	prev := urlRateMap[uid]
	var recent []time.Time
	for _, ts := range prev {
		if ts.After(cutoff) {
			recent = append(recent, ts)
		}
	}
	if len(recent) >= 20 {
		urlRateMap[uid] = recent
		return false
	}
	urlRateMap[uid] = append(recent, now)
	return true
}

func handleImport(w http.ResponseWriter, r *http.Request) {
	uid := getUID(r)

	var body struct {
		Text string `json:"text"`
		URL  string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	hasText := body.Text != ""
	hasURL := body.URL != ""

	if hasText == hasURL {
		writeError(w, http.StatusBadRequest, "exactly one of text or url must be provided")
		return
	}

	if hasText && len(body.Text) > 100*1024 {
		writeError(w, http.StatusRequestEntityTooLarge, "text exceeds 100 KB limit")
		return
	}

	var result *parser.ParsedRecipe

	if hasURL {
		if !allowURLFetch(uid) {
			writeError(w, http.StatusTooManyRequests, "too many URL import requests — please wait or paste text directly")
			return
		}
		var err error
		result, err = parser.FetchAndParse(body.URL, 10*time.Second)
		if err != nil {
			writeError(w, http.StatusBadGateway, "could not fetch URL: "+err.Error())
			return
		}
	} else {
		result = parser.Parse(body.Text)
	}

	result.Ingredients = coalesceSlice(result.Ingredients)
	result.Equipment = coalesceSlice(result.Equipment)
	result.Sections = coalesceSlice(result.Sections)
	result.Warnings = coalesceSlice(result.Warnings)

	writeJSON(w, http.StatusOK, result)
}
