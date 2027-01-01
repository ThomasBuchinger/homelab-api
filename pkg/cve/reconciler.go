package cve

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/thomasbuchinger/homelab-api/pkg/common"
)

const feedRequestTimeout = 60 * time.Second

// Reconciler orchestrates one cycle of the CVE warning feed: fetch, parse,
// dedup, classify new entries with the LLM, save. Vendor policy is applied
// at display time in GroupedView, not at classification time.
type Reconciler struct {
	feedConfig FeedConfig
	statePath  string
	logger     *zap.SugaredLogger

	// The LLM endpoint (URL, model) and API key are read from the common
	// configuration at construction.
	llmBaseURL string
	llmModel   string
	llmApiKey  string

	mu      sync.Mutex
	entries []StateEntry
	lastErr error
}

// NewReconciler builds the reconciler. The LLM endpoint (URL, model) and
// API key are read from the common configuration at construction; only
// feed config, state path, and logger are injected.
func NewReconciler(cfg FeedConfig, statePath string, logger *zap.SugaredLogger) *Reconciler {
	conf := common.GetServerConfig()

	entries, err := LoadState(statePath)
	if err != nil {
		logger.Errorw("Could not load CVE state, starting with an empty state", "error", err)
		entries = nil
	}

	return &Reconciler{
		feedConfig: cfg,
		statePath:  statePath,
		logger:     logger,

		llmBaseURL: conf.Homelab.Cve.LlmBaseURL,
		llmModel:   conf.Homelab.Cve.LlmModel,
		llmApiKey:  conf.Homelab.Cve.LlmApiKey,

		entries: entries,
	}
}

// Reconcile runs one full cycle: fetch the feed, keep only entries within
// the retention window, skip entries already in the state, classify new
// entries, drop expired entries from memory, save. A cycle failure is
// recorded in the error variable (served with the page data) and cleared
// when a subsequent cycle succeeds.
func (r *Reconciler) Reconcile(ctx context.Context) {
	if len(r.feedConfig.SourceList) == 0 {
		r.setErr(errors.New("no feed source configured"))
		return
	}
	feedURL := r.feedConfig.SourceList[0]

	data, err := fetchFeed(ctx, feedURL)
	if err != nil {
		r.setErr(fmt.Errorf("fetching feed %s: %w", feedURL, err))
		return
	}
	feedEntries, err := ParseAtomFeed(data)
	if err != nil {
		r.setErr(err)
		return
	}

	// The feed carries years of history; only advisories within the
	// retention window are ingested, so the old backlog is never
	// classified (no LLM calls for it) nor served.
	now := time.Now()
	feedEntries = freshFeedEntries(feedEntries, now)

	// Determine which entries are new; classification (network calls) runs
	// outside the lock so the page stays servable during a cycle.
	r.mu.Lock()
	var newFeeds []FeedEntry
	for _, feedEntry := range feedEntries {
		if r.indexOf(feedEntry.Id) < 0 {
			newFeeds = append(newFeeds, feedEntry)
		}
	}
	r.mu.Unlock()

	var cycleErrs []error
	type classifiedEntry struct {
		feed FeedEntry
		cls  llmClassification
	}
	var classified []classifiedEntry
	for _, feedEntry := range newFeeds {
		classification, err := r.classifyEntry(ctx, feedEntry)
		if err != nil {
			// Hard LLM failure: the entry is not written to the state
			// file and is retried on the next cycle.
			cycleErrs = append(cycleErrs, fmt.Errorf("classifying entry %s: %w", feedEntry.Id, err))
			continue
		}
		classified = append(classified, classifiedEntry{feed: feedEntry, cls: classification})
	}

	r.mu.Lock()
	// Entries already in the state are never re-classified; a revised
	// advisory only refreshes its displayed text.
	for _, feedEntry := range feedEntries {
		if idx := r.indexOf(feedEntry.Id); idx >= 0 {
			refreshRevision(&r.entries[idx], feedEntry)
		}
	}
	for _, c := range classified {
		r.entries = append(r.entries, StateEntry{
			PubDate: firstNonEmpty(c.feed.Published, c.feed.Updated),
			Title:   c.feed.Title,
			Text:    c.feed.Summary,
			Link:    c.feed.Link,
			Id:      c.feed.Id,
			Vendor:  c.cls.Vendor,
			Product: c.cls.Product,
		})
	}
	// Entries that aged past the retention window during runtime are
	// dropped from memory as well, so the served view matches the state
	// file. Newly classified entries are fresh by construction and
	// survive.
	r.entries = dropExpired(r.entries, now)
	r.mu.Unlock()

	if err := SaveState(r.statePath, r.entries); err != nil {
		cycleErrs = append(cycleErrs, err)
	}

	if len(cycleErrs) > 0 {
		joined := errors.Join(cycleErrs...)
		r.setErr(joined)
		// The reasons are served with the page data verbatim (the banner
		// renders the joined multi-line error); log the first one here so a
		// failing cycle is diagnosable from the server log alone.
		r.logger.Errorw("CVE reconcile cycle finished with errors",
			"errors", len(cycleErrs),
			"first_error", cycleErrs[0].Error())
	} else {
		r.setErr(nil)
	}
}

// CurrentError returns the current cycle error, or nil when the last
// cycle succeeded.
func (r *Reconciler) CurrentError() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lastErr
}

// GroupedView returns the stored entries grouped by the current vendor
// policy, newest first, for the BFF. The state file stores the raw
// classification only; the current configuration is applied here, so
// configuration edits move entries between shown/unknown/filtered
// immediately — no LLM re-run, no waiting for the next cycle.
func (r *Reconciler) GroupedView() (shown []StateEntry, unknown []StateEntry) {
	r.mu.Lock()
	entries := slices.Clone(r.entries)
	r.mu.Unlock()

	shown = []StateEntry{}
	unknown = []StateEntry{}
	for _, e := range entries {
		switch ApplyPolicy(e.Vendor, e.Product, r.feedConfig) {
		case PolicyShown:
			shown = append(shown, e)
		case PolicyUnknown:
			unknown = append(unknown, e)
		}
	}

	newestFirst := func(a, b StateEntry) bool {
		at, errA := time.Parse(time.RFC3339, a.PubDate)
		bt, errB := time.Parse(time.RFC3339, b.PubDate)
		if errA != nil || errB != nil {
			return false // unparseable dates sort last
		}
		return at.After(bt)
	}
	sort.SliceStable(shown, func(i, j int) bool { return newestFirst(shown[i], shown[j]) })
	sort.SliceStable(unknown, func(i, j int) bool { return newestFirst(unknown[i], unknown[j]) })
	return shown, unknown
}

// refreshRevision updates the displayed title and text of a stored entry
// when CERT.at revised the advisory (the feed updated timestamp is newer
// than what is stored). It is never re-classified.
func refreshRevision(entry *StateEntry, feedEntry FeedEntry) {
	feedUpdated, err := time.Parse(time.RFC3339, feedEntry.Updated)
	if err != nil {
		return
	}
	stored, err := time.Parse(time.RFC3339, entry.PubDate)
	if err != nil {
		return
	}
	if feedUpdated.After(stored) {
		entry.Title = feedEntry.Title
		entry.Text = feedEntry.Summary
		entry.PubDate = feedEntry.Updated
	}
}

func (r *Reconciler) indexOf(id string) int {
	for i := range r.entries {
		if r.entries[i].Id == id {
			return i
		}
	}
	return -1
}

func (r *Reconciler) setErr(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastErr = err
}

func fetchFeed(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: feedRequestTimeout}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("feed endpoint returned %s", res.Status)
	}
	return io.ReadAll(res.Body)
}

// freshFeedEntries keeps only feed entries whose effective publication date
// (Published, falling back to Updated — the same value stored as PubDate)
// lies within the state retention window. The CERT.at feed carries years of
// history; filtering here keeps the old backlog out of memory, out of the
// classification, and out of the served view. Entries with unparseable dates
// are kept: their age cannot be determined.
func freshFeedEntries(feedEntries []FeedEntry, now time.Time) []FeedEntry {
	fresh := make([]FeedEntry, 0, len(feedEntries))
	for _, e := range feedEntries {
		if withinRetention(firstNonEmpty(e.Published, e.Updated), now) {
			fresh = append(fresh, e)
		}
	}
	return fresh
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
