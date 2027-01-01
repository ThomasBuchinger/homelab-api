package cve

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/goccy/go-yaml"
)

// stateRetention is the retention window for advisories: entries older than
// this are dropped from the in-memory state on every cycle and from the
// state file on save; feed entries older than the window are never ingested
// at all.
const stateRetention = 30 * 24 * time.Hour

// withinRetention reports whether the RFC3339 date lies within the retention
// window ending at now. Unparseable (including empty) dates are kept: their
// age cannot be determined.
func withinRetention(date string, now time.Time) bool {
	t, err := time.Parse(time.RFC3339, date)
	return err != nil || !t.Before(now.Add(-stateRetention))
}

// dropExpired removes entries whose PubDate is older than the retention
// window, keeping the order of the rest. It is applied to the in-memory
// state on every cycle and to the state file on save.
func dropExpired(entries []StateEntry, now time.Time) []StateEntry {
	kept := make([]StateEntry, 0, len(entries))
	for _, e := range entries {
		if withinRetention(e.PubDate, now) {
			kept = append(kept, e)
		}
	}
	return kept
}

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
	data, err := yaml.Marshal(dropExpired(entries, now))
	if err != nil {
		return fmt.Errorf("marshalling state %s: %w", path, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing state %s: %w", path, err)
	}
	return nil
}
