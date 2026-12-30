package cve

import (
	"fmt"
	"os"

	"github.com/goccy/go-yaml"
)

// GeneralVendor is the reserved pseudo-vendor that displays general CERT.at
// advice without a specific subject, and carries the failed_classification
// marker. The canonical spelling is used in the config key, the prompt
// anchor, and the failure marker alike.
const GeneralVendor = "General"

// FeedConfig holds the entire configuration document: the source list, the
// prompts, and the vendor entries (with their aliases, products, excluded
// products, exclusion flags, and instructions).
type FeedConfig struct {
	SourceList []string                `yaml:"sourceList"`
	Prompts    FeedPrompts             `yaml:"prompts"`
	Vendor     map[string]VendorConfig `yaml:"vendor"`
}

type FeedPrompts struct {
	Classification      string `yaml:"classification"`
	AddReclassification string `yaml:"add_reclassification"`
}

// VendorConfig is one curated vendor. Excluded defaults to false when
// omitted — not-mentioned means not-excluded. Aliases are prompt anchors
// only; no code path touches them.
type VendorConfig struct {
	Excluded         bool     `yaml:"excluded"`
	Instructions     string   `yaml:"instructions"`
	Products         []string `yaml:"products"`
	ExcludedProducts []string `yaml:"excludedProducts"`
	Aliases          []string `yaml:"aliases"`
}

// LoadFeedConfig loads and validates the configuration: the source list
// must contain exactly one element; anything else fails loudly.
func LoadFeedConfig(path string) (FeedConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return FeedConfig{}, fmt.Errorf("reading feed config %s: %w", path, err)
	}
	var cfg FeedConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return FeedConfig{}, fmt.Errorf("parsing feed config %s: %w", path, err)
	}
	if len(cfg.SourceList) != 1 {
		return FeedConfig{}, fmt.Errorf("feed config %s: sourceList must contain exactly one element, got %d", path, len(cfg.SourceList))
	}
	return cfg, nil
}
