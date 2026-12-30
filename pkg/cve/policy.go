package cve

import "slices"

// Policy outcomes returned by ApplyPolicy.
const (
	PolicyShown    = "shown"
	PolicyUnknown  = "unknown"
	PolicyFiltered = "filtered"
)

// ApplyPolicy decides how an entry is displayed under the current vendor
// configuration. Vendor policy is applied at display time, so configuration
// edits take effect immediately for all entries in the state window
// without re-running the LLM.
//
// Returns one of the strings "shown", "unknown", or "filtered".
func ApplyPolicy(vendor string, product string, cfg FeedConfig) string {
	if vendor == GeneralVendor {
		return PolicyShown
	}
	v, ok := cfg.Vendor[vendor]
	if !ok {
		return PolicyUnknown
	}
	// An entry of an excluded vendor is always filtered.
	if v.Excluded {
		return PolicyFiltered
	}
	// Under an included vendor, a product listed in excludedProducts is filtered.
	if slices.Contains(v.ExcludedProducts, product) {
		return PolicyFiltered
	}
	// A product equal to the vendor key is the classification's way of
	// saying "no real subcategory — vendor-level advisory". It takes the
	// vendor's stance directly instead of product-list curation. Excluded
	// vendors never reach this point; they are filtered above.
	if product != "" && product == vendor {
		return PolicyShown
	}
	// Product-level curation is opt-in: only when a vendor declares a
	// products list are its unlisted products (including an empty product)
	// treated as unknown. A vendor without a products list is covered
	// entirely by its vendor-level stance.
	if declaresProductList(v) {
		if slices.Contains(v.Products, product) {
			return PolicyShown
		}
		return PolicyUnknown
	}
	return PolicyShown
}

// declaresProductList reports whether the operator curated a product list
// for the vendor. Product lists — including under excluded vendors —
// double as classification anchors.
func declaresProductList(v VendorConfig) bool {
	return len(v.Products) > 0 || len(v.ExcludedProducts) > 0
}
