package cve

import "testing"

// policyFixture covers every decision-table cell: an excluded vendor, an
// included vendor with a products list (products + excludedProducts), an
// included vendor without any products list, and the reserved General
// pseudo-vendor.
func policyFixture() FeedConfig {
	return FeedConfig{
		SourceList: []string{"https://www.cert.at/cert-at.de.warnings.atom_1.0.xml"},
		Vendor: map[string]VendorConfig{
			"General": {},
			"Azure": {
				Products:         []string{"AKS", "Azure Kubernetes Service", "ACR"},
				ExcludedProducts: []string{"Azure Functions", "Azure Container Apps"},
			},
			"Microsoft": {
				Excluded: true,
			},
			"Ruby": {},
			"Linux": {
				Aliases:  []string{"ubuntu", "debian"},
				Products: []string{"kernel", "default packages"},
			},
			"PHP": {
				Excluded:         true,
				ExcludedProducts: []string{"laravel"},
			},
			"Cisco": {
				Excluded: true,
			},
		},
	}
}

func Test_ApplyPolicy(t *testing.T) {
	cfg := policyFixture()

	tests := []struct {
		name    string
		vendor  string
		product string
		want    string
	}{
		// Excluded vendor: always filtered, any product.
		{"excluded vendor, listed product", "Microsoft", "Exchange Server", PolicyFiltered},
		{"excluded vendor, unlisted product", "Microsoft", "Office", PolicyFiltered},
		{"excluded vendor, empty product", "Microsoft", "", PolicyFiltered},
		{"excluded vendor with excludedProducts, hit", "PHP", "laravel", PolicyFiltered},
		{"excluded vendor with excludedProducts, miss", "PHP", "wordpress", PolicyFiltered},
		{"excluded vendor cisco", "Cisco", "IOS", PolicyFiltered},

		// Included vendor with a products list: products shown,
		// excludedProducts filtered, everything else unknown.
		{"included vendor, listed product", "Azure", "AKS", PolicyShown},
		{"included vendor, listed product alias form", "Azure", "Azure Kubernetes Service", PolicyShown},
		{"included vendor, excludedProducts hit", "Azure", "Azure Functions", PolicyFiltered},
		{"included vendor, excludedProducts hit 2", "Azure", "Azure Container Apps", PolicyFiltered},
		{"included vendor, unlisted product", "Azure", "Logic Apps", PolicyUnknown},
		{"included vendor, empty product is unknown under products list", "Azure", "", PolicyUnknown},
		{"vendor with products list, unlisted product", "Linux", "bash", PolicyUnknown},
		{"vendor with products list, listed product", "Linux", "kernel", PolicyShown},

		// vendor=product: the vendor-level answer for advisories with no
		// real subcategory. It takes the vendor's stance instead of
		// product-list curation; excluded vendors stay filtered.
		{"vendor=product under products list is shown", "Linux", "Linux", PolicyShown},
		{"vendor=product under products list (azure)", "Azure", "Azure", PolicyShown},
		{"vendor=product without products list is shown", "Ruby", "Ruby", PolicyShown},
		{"excluded vendor with vendor=product is filtered", "Microsoft", "Microsoft", PolicyFiltered},
		{"excluded PHP with vendor=product is filtered", "PHP", "PHP", PolicyFiltered},

		// Included vendor without a products list: covered entirely by
		// its vendor-level stance, any product is shown.
		{"vendor without products list, empty product", "Ruby", "", PolicyShown},
		{"vendor without products list, any product", "Ruby", "rails", PolicyShown},

		// General pseudo-vendor always displays.
		{"General, empty product", "General", "", PolicyShown},
		{"General, failed_classification marker", "General", "failed_classification", PolicyShown},
		{"General, any product", "General", "anything", PolicyShown},

		// Unknown labels.
		{"unknown vendor", "Oracle", "", PolicyUnknown},
		{"unknown vendor, with product", "Oracle", "Database", PolicyUnknown},
		// Aliases are not canonical keys: an alias is unknown to the code.
		{"alias is not a canonical key", "ubuntu", "kernel", PolicyUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ApplyPolicy(tt.vendor, tt.product, cfg)
			if got != tt.want {
				t.Errorf("ApplyPolicy(%q, %q) = %q, want %q", tt.vendor, tt.product, got, tt.want)
			}
		})
	}
}
