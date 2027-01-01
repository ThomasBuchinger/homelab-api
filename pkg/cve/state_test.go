package cve

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// testNow is the fixed reference time for the state tests. All timestamps in
// the tests are absolute, so they never depend on the wall clock.
var testNow = time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)

func Test_SaveLoadState_RoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cve-state.yaml")

	entries := []StateEntry{
		{
			PubDate: "2026-12-09T10:05:00Z",
			Title:   "Kritische Sicherheitslücke in Microsoft IIS/ASP.NET",
			Text:    "<p class=\"block\">Beschreibung</p>",
			Link:    "https://www.cert.at/de/warnungen/2026/12/kritische-schwachstellen-in-iis",
			Id:      "https://www.cert.at/de/warnungen/2026/12/kritische-schwachstellen-in-iis",
			Vendor:  "Microsoft",
			Product: "IIS",
			State:   "",
		},
		{
			PubDate: "2026-11-30T08:15:00Z",
			Title:   "Ruby on Rails: Mehrere Sicherheitslücken behoben",
			Text:    "<p class=\"block\">Aktuelle Rails-Version einspielen.</p>",
			Link:    "https://www.cert.at/de/warnungen/2026/11/ruby-on-rails-mehre-sicherheitsluecken",
			Id:      "https://www.cert.at/de/warnungen/2026/11/ruby-on-rails-mehre-sicherheitsluecken",
			Vendor:  "General",
			Product: "failed_classification",
		},
	}

	if err := saveState(path, entries, testNow); err != nil {
		t.Fatalf("SaveState() returned error: %v", err)
	}
	loaded, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState() returned error: %v", err)
	}

	if len(loaded) != len(entries) {
		t.Fatalf("loaded %d entries, want %d", len(loaded), len(entries))
	}
	for i := range entries {
		if loaded[i] != entries[i] {
			t.Errorf("entry %d = %+v, want %+v", i, loaded[i], entries[i])
		}
	}
}

func Test_SaveState_PrunesEntriesOlderThan30Days(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cve-state.yaml")

	// Absolute timestamps relative to testNow (2026-12-30): 29 days and
	// 31 days in the past, straddling the 30-day retention cutoff
	// (2026-11-30T00:00:00Z).
	entries := []StateEntry{
		{PubDate: "2026-12-01T00:00:00Z", Id: "recent", Title: "recent", Vendor: "Azure", Product: "AKS"},
		{PubDate: "2026-11-29T00:00:00Z", Id: "old", Title: "old", Vendor: "Azure", Product: "ACR"},
	}
	if err := saveState(path, entries, testNow); err != nil {
		t.Fatalf("SaveState() returned error: %v", err)
	}
	loaded, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState() returned error: %v", err)
	}

	if len(loaded) != 1 {
		t.Fatalf("expected the old entry to be pruned, got %d entries: %+v", len(loaded), loaded)
	}
	if loaded[0].Id != "recent" {
		t.Errorf("kept entry Id = %q, want %q", loaded[0].Id, "recent")
	}
}

func Test_DropExpired_KeepsUnparseableDates(t *testing.T) {
	// Unparseable (including empty) dates have an undeterminable age and
	// must survive, mirroring the retention semantics of the state file.
	entries := []StateEntry{
		{Id: "recent", PubDate: "2026-12-01T00:00:00Z"},
		{Id: "old", PubDate: "2026-11-29T00:00:00Z"},
		{Id: "unparseable", PubDate: "not-a-date"},
		{Id: "empty", PubDate: ""},
	}

	kept := dropExpired(entries, testNow)

	if len(kept) != 3 {
		t.Fatalf("expected 3 entries, got %d: %+v", len(kept), kept)
	}
	want := []string{"recent", "unparseable", "empty"}
	for i, id := range want {
		if kept[i].Id != id {
			t.Errorf("entry %d = %q, want %q", i, kept[i].Id, id)
		}
	}
}

func Test_SaveState_RevisionUpdateSurvives(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cve-state.yaml")

	entries := []StateEntry{
		{
			PubDate: "2026-12-09T10:05:00Z",
			Title:   "Ursprünglicher Titel",
			Text:    "<p>Ursprünglicher Text</p>",
			Link:    "https://www.cert.at/de/warnungen/2026/12/revidierte-warnung",
			Id:      "https://www.cert.at/de/warnungen/2026/12/revidierte-warnung",
			Vendor:  "Azure",
			Product: "AKS",
		},
	}
	if err := saveState(path, entries, testNow); err != nil {
		t.Fatalf("SaveState() returned error: %v", err)
	}

	// Simulate a revision: title and text refresh, classification stays.
	loaded, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState() returned error: %v", err)
	}
	loaded[0].Title = "Revidierter Titel"
	loaded[0].Text = "<p>Revidierter Text</p>"
	loaded[0].PubDate = "2026-12-09T14:30:00Z"

	if err := saveState(path, loaded, testNow); err != nil {
		t.Fatalf("SaveState() after revision returned error: %v", err)
	}
	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState() after revision returned error: %v", err)
	}
	if len(reloaded) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(reloaded))
	}
	if reloaded[0].Title != "Revidierter Titel" || reloaded[0].Text != "<p>Revidierter Text</p>" {
		t.Errorf("revision did not survive: %+v", reloaded[0])
	}
	if reloaded[0].Vendor != "Azure" || reloaded[0].Product != "AKS" {
		t.Errorf("classification must not change on revision: %+v", reloaded[0])
	}
}

func Test_LoadState_MissingFileIsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does-not-exist.yaml")
	entries, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState() on missing file returned error: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("expected no entries, got %d", len(entries))
	}
}

func Test_LoadFeedConfig_ExactlyOneSource(t *testing.T) {
	dir := t.TempDir()

	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}

	valid := write("valid.yaml", `
sourceList:
- https://www.cert.at/cert-at.de.warnings.atom_1.0.xml
prompts:
  classification: |
    Classify this text.
  add_reclassification: |
    Make sure to set new=true.
vendor:
  General:
    excluded: false
    instructions: Category for general advice, no specific vendor
  Azure:
    products:
    - AKS
    excludedProducts:
    - Azure Functions
`)
	cfg, err := LoadFeedConfig(valid)
	if err != nil {
		t.Fatalf("LoadFeedConfig() on valid config returned error: %v", err)
	}
	if len(cfg.SourceList) != 1 {
		t.Errorf("SourceList = %v, want one element", cfg.SourceList)
	}
	if cfg.Prompts.Classification == "" || cfg.Prompts.AddReclassification == "" {
		t.Errorf("prompts not loaded: %+v", cfg.Prompts)
	}
	azure := cfg.Vendor["Azure"]
	if len(azure.Products) != 1 || azure.Products[0] != "AKS" {
		t.Errorf("Azure products = %v", azure.Products)
	}
	if len(azure.ExcludedProducts) != 1 || azure.ExcludedProducts[0] != "Azure Functions" {
		t.Errorf("Azure excludedProducts = %v", azure.ExcludedProducts)
	}
	// excluded defaults to false when omitted
	if cfg.Vendor["General"].Excluded {
		t.Error("General must not be excluded by default")
	}

	zero := write("zero.yaml", "sourceList: []\n")
	if _, err := LoadFeedConfig(zero); err == nil {
		t.Error("expected an error for an empty sourceList, got nil")
	}

	two := write("two.yaml", "sourceList:\n- https://a.example/feed.atom\n- https://b.example/feed.atom\n")
	if _, err := LoadFeedConfig(two); err == nil {
		t.Error("expected an error for two sourceList elements, got nil")
	}

	missing := filepath.Join(dir, "missing.yaml")
	if _, err := LoadFeedConfig(missing); err == nil {
		t.Error("expected an error for a missing config file, got nil")
	}
}
