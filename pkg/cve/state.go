package cve

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/goccy/go-yaml"
)

// stateRetention is the window of the state file: entries older than this
// are implicitly dropped on save.
const stateRetention = 30 * 24 * time.Hour

// StateEntry is one persisted advisory with its raw classification. The
// state field exists for a future acknowledged lifecycle but nothing
// flips it yet.
type StateEntry struct {
	PubDate string `yaml:"pubDate" json:"published"`
	Title   string `yaml:"title" json:"title"`
	Text    string `yaml:"text" json:"text"`
	Link    string `yaml:"link" json:"link"`
	Id      string `yaml:"id" json:"id"`
	Vendor  string `yaml:"vendor" json:"vendor"`
	Product string `yaml:"product" json:"product"`
	State   string `yaml:"state" json:"-"`
}

// LoadState reads the state file. The file is ephemeral by design: a
// missing file simply means nothing was classified yet.
func LoadState(path string) ([]StateEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading state %s: %w", path, err)
	}
	var entries []StateEntry
	if err := yaml.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("parsing state %s: %w", path, err)
	}
	return entries, nil
}

// SaveState writes all entries; entries older than 30 days are implicitly
// dropped.
func SaveState(path string, entries []StateEntry) error {
	return saveState(path, entries, time.Now())
}

// saveState is SaveState with an injectable reference time, so tests can use
// absolute timestamps instead of depending on the wall clock.
func saveState(path string, entries []StateEntry, now time.Time) error {
	kept := make([]StateEntry, 0, len(entries))
	cutoff := now.Add(-stateRetention)
	for _, e := range entries {
		if t, err := time.Parse(time.RFC3339, e.PubDate); err == nil && t.Before(cutoff) {
			continue
		}
		kept = append(kept, e)
	}
	data, err := yaml.Marshal(kept)
	if err != nil {
		return fmt.Errorf("marshalling state %s: %w", path, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing state %s: %w", path, err)
	}
	return nil
}
