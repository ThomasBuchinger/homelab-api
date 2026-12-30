package cve

import (
	"strings"
	"testing"
)

// atomFeedFixture is a realistic Atom feed modeled on the actual CERT.at
// warnings feed: the feed-level title/link/subtitle, entries without an
// <id> element (the id is the <link> href), an author, updated/published
// timestamps, and an HTML-escaped summary.
const atomFeedFixture = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:dc="http://purl.org/dc/elements/1.1/"><title>CERT.at - Warnungen</title><link rel="alternate" href="https://www.cert.at"/><subtitle>Dieser Feed beinhaltet alle Warnungen von www.CERT.at</subtitle><entry><title>Kritische Sicherheitslücke in Microsoft IIS/ASP.NET (NemesIIS) - aktiv ausgenutzt - Updates verfügbar</title><link rel="alternate" href="https://www.cert.at/de/warnungen/2026/12/kritische-schwachstellen-in-iis"/><author><name>CERT.at</name></author><updated>2026-12-09T11:02:56Z</updated><published>2026-12-09T10:05:00Z</published><summary type="html">&lt;p class=&quot;block&quot;&gt;Beschreibung&lt;/p&gt;&#13;
&lt;p class=&quot;block&quot;&gt;In ASP.NET auf dem Microsoft .NET Framework existiert eine kritische Sicherheitsl&amp;uuml;cke (&amp;bdquo;NemesIIS&amp;ldquo;).&lt;/p&gt;</summary></entry><entry><title>Ruby on Rails: Mehrere Sicherheitslücken behoben</title><link rel="alternate" href="https://www.cert.at/de/warnungen/2026/11/ruby-on-rails-mehre-sicherheitsluecken"/><author><name>CERT.at</name></author><updated>2026-11-30T08:15:00Z</updated><published>2026-11-30T08:15:00Z</published><summary type="html">&lt;p class=&quot;block&quot;&gt;Aktuelle Rails-Version einspielen.&lt;/p&gt;</summary></entry></feed>`

func Test_ParseAtomFeed(t *testing.T) {
	entries, err := ParseAtomFeed([]byte(atomFeedFixture))
	if err != nil {
		t.Fatalf("ParseAtomFeed() returned error: %v", err)
	}

	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}

	first := entries[0]
	// The feed has no <id> element: the entry id is the <link> href.
	if want := "https://www.cert.at/de/warnungen/2026/12/kritische-schwachstellen-in-iis"; first.Id != want {
		t.Errorf("Id = %q, want %q", first.Id, want)
	}
	if first.Link != first.Id {
		t.Errorf("Link = %q, want the same as Id %q", first.Link, first.Id)
	}
	if want := "Kritische Sicherheitslücke in Microsoft IIS/ASP.NET (NemesIIS) - aktiv ausgenutzt - Updates verfügbar"; first.Title != want {
		t.Errorf("Title = %q, want %q", first.Title, want)
	}
	if first.Updated != "2026-12-09T11:02:56Z" {
		t.Errorf("Updated = %q, want %q", first.Updated, "2026-12-09T11:02:56Z")
	}
	if first.Published != "2026-12-09T10:05:00Z" {
		t.Errorf("Published = %q, want %q", first.Published, "2026-12-09T10:05:00Z")
	}
	// The summary is HTML-escaped in the feed; XML unescaping yields the
	// HTML itself. HTML entities inside the summary (e.g. &uuml;) remain
	// as-is — they are decoded when the page renders the HTML.
	if !strings.Contains(first.Summary, `<p class="block">`) {
		t.Errorf("Summary does not contain unescaped HTML: %q", first.Summary)
	}
	if !strings.Contains(first.Summary, `Sicherheitsl&uuml;cke (&bdquo;NemesIIS&ldquo;)`) {
		t.Errorf("Summary does not contain the HTML entity text: %q", first.Summary)
	}

	second := entries[1]
	if want := "https://www.cert.at/de/warnungen/2026/11/ruby-on-rails-mehre-sicherheitsluecken"; second.Id != want {
		t.Errorf("second Id = %q, want %q", second.Id, want)
	}
	if second.Updated != second.Published {
		t.Errorf("second Updated = %q, want equal to Published %q", second.Updated, second.Published)
	}
}

func Test_ParseAtomFeed_Malformed(t *testing.T) {
	if _, err := ParseAtomFeed([]byte("<feed><entry>")); err == nil {
		t.Error("expected an error for malformed XML, got nil")
	}
	if _, err := ParseAtomFeed([]byte("not xml at all")); err == nil {
		t.Error("expected an error for non-XML input, got nil")
	}
}

func Test_ParseAtomFeed_NoEntries(t *testing.T) {
	empty := `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom"><title>CERT.at - Warnungen</title><link rel="alternate" href="https://www.cert.at"/></feed>`
	entries, err := ParseAtomFeed([]byte(empty))
	if err != nil {
		t.Fatalf("ParseAtomFeed() returned error: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("expected 0 entries, got %d", len(entries))
	}
}
