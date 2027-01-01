package cve

import "testing"

// The feed entries use absolute timestamps relative to testNow (defined in
// state_test.go): 2026-12-30T00:00:00Z, so the retention cutoff is
// 2026-11-30T00:00:00Z.

func Test_FreshFeedEntries_KeepsOnlyWithinRetention(t *testing.T) {
	feed := []FeedEntry{
		{Id: "fresh", Published: "2026-12-01T00:00:00Z", Updated: "2026-12-02T00:00:00Z"},
		{Id: "at-cutoff", Published: "2026-11-30T00:00:00Z"},
		{Id: "old", Published: "2026-11-29T00:00:00Z"},
		{Id: "no-published", Updated: "2026-12-05T00:00:00Z"},
		{Id: "old-published-recent-update", Published: "2026-06-01T00:00:00Z", Updated: "2026-12-20T00:00:00Z"},
		{Id: "unparseable", Published: "not-a-date"},
		{Id: "no-dates"},
	}

	fresh := freshFeedEntries(feed, testNow)

	// Order is preserved; the old entry (including the one revised long
	// after publication — its effective date is the old Published value)
	// and only the fresh ones survive.
	want := []string{"fresh", "at-cutoff", "no-published", "unparseable", "no-dates"}
	if len(fresh) != len(want) {
		t.Fatalf("kept %d entries, want %d: %+v", len(fresh), len(want), fresh)
	}
	for i, id := range want {
		if fresh[i].Id != id {
			t.Errorf("entry %d = %q, want %q", i, fresh[i].Id, id)
		}
	}
}