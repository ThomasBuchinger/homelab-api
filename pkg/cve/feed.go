package cve

import (
	"encoding/xml"
	"fmt"
)

// FeedEntry is one entry of a parsed Atom warnings feed. The CERT.at feed
// has no <id> element, so the entry id is the href of its <link> element:
// stable, unique per advisory, and human-debuggable.
type FeedEntry struct {
	Id        string
	Title     string
	Link      string
	Updated   string
	Published string
	Summary   string
}

type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	Title     string   `xml:"title"`
	Link      atomLink `xml:"link"`
	Updated   string   `xml:"updated"`
	Published string   `xml:"published"`
	Summary   string   `xml:"summary"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
}

// ParseAtomFeed parses an Atom warnings feed into its entries. The Dublin
// Core fields are not needed and therefore not parsed.
func ParseAtomFeed(data []byte) ([]FeedEntry, error) {
	var feed atomFeed
	if err := xml.Unmarshal(data, &feed); err != nil {
		return nil, fmt.Errorf("parsing atom feed: %w", err)
	}
	entries := make([]FeedEntry, 0, len(feed.Entries))
	for _, e := range feed.Entries {
		entries = append(entries, FeedEntry{
			Id:        e.Link.Href,
			Title:     e.Title,
			Link:      e.Link.Href,
			Updated:   e.Updated,
			Published: e.Published,
			Summary:   e.Summary,
		})
	}
	return entries, nil
}
