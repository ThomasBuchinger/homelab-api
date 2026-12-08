package keycloakhelper

import (
	"fmt"
	"strings"
	"testing"
)

// immichDoc is a realistic Immich configuration document modeled on the
// live immich-app-config secret, with the clientSecret in the %s position.
// It contains the sibling keys the sync must never touch (storage template,
// login page message, password login) and a comment that must survive.
const immichDoc = `storageTemplate:
  enabled: true
# the login page message
oauth:
  issuerUrl: https://idp-url.example.com/oauth/path
  clientId: immich
  clientSecret: %s
  enabled: true
  buttonText: Login with IDP
  autoLaunch: false
newVersionCheck:
  enabled: true
server:
  externalDomain: "https://immich.external.com"
  loginPageMessage: "Photos"
`

// matrixDoc is a realistic MAS user-keycloak configuration document modeled
// on the live matrix-matrix-authentication-service secret, with the
// client_secret in the %s position. Matrix has exactly one OIDC provider,
// so the path addresses the first element by index.
const matrixDoc = `upstream_oauth2:
  providers:
  - id: keycloak
    alias: Keycloak
    issuer: https://keycloak-url.example.com/realms/myrealm
    client_id: matrix
    client_secret: %s
    scopes:
    - openid
    - email
    discover: true
telemetry:
  enabled: false
`

func Test_SetSecretAtPath(t *testing.T) {
	tests := []struct {
		name       string
		doc        string
		path       string
		secret     string
		wantDoc    string
		wantChange bool
		wantErr    bool
	}{
		// Decision table: an unchanged value does not apply, a differing
		// value does.
		{"unchanged_no_change_and_byte_identical", fmt.Sprintf(immichDoc, "livesecret123"), "$.oauth.clientSecret", "livesecret123", fmt.Sprintf(immichDoc, "livesecret123"), false, false},
		{"unchanged_quoted_value_still_no_change", fmt.Sprintf(immichDoc, `"livesecret123"`), "$.oauth.clientSecret", "livesecret123", fmt.Sprintf(immichDoc, `"livesecret123"`), false, false},
		{"rotation_applies", fmt.Sprintf(immichDoc, "oldsecret"), "$.oauth.clientSecret", "livesecret123", fmt.Sprintf(immichDoc, "livesecret123"), true, false},
		{"manual_drift_is_corrected", fmt.Sprintf(immichDoc, "manually-edited"), "$.oauth.clientSecret", "livesecret123", fmt.Sprintf(immichDoc, "livesecret123"), true, false},

		// Both real configured paths against realistic fixture documents.
		{"matrix_path_against_realistic_document", fmt.Sprintf(matrixDoc, "oldsecret"), "$.upstream_oauth2.providers[0].client_secret", "livesecret123", fmt.Sprintf(matrixDoc, "livesecret123"), true, false},
		{"immich_path_against_realistic_document", fmt.Sprintf(immichDoc, "oldsecret"), "$.oauth.clientSecret", "livesecret123", fmt.Sprintf(immichDoc, "livesecret123"), true, false},

		// Comments and key order survive the round trip, so the effective
		// diff of a sync is limited to the secret line.
		{"comments_survive_round_trip", fmt.Sprintf(immichDoc, "oldsecret"), "$.oauth.clientSecret", "newsecret", fmt.Sprintf(immichDoc, "newsecret"), true, false},
		{"key_order_survives_round_trip", fmt.Sprintf(matrixDoc, "oldsecret"), "$.upstream_oauth2.providers[0].client_secret", "newsecret", fmt.Sprintf(matrixDoc, "newsecret"), true, false},
		{"trailing_comment_on_secret_line_preserved", "a:\n  b: old # keep me\n  c: 1\n", "$.a.b", "new", "a:\n  b: new # keep me\n  c: 1\n", true, false},

		// Replaced values render via the library's value-to-node conversion.
		{"replace_quoted_value_for_value", "a:\n  b: \"old\"\n", "$.a.b", "newsecret", "a:\n  b: newsecret\n", true, false},
		{"replace_secret_with_hash_is_quoted", "a:\n  b: old\n", "$.a.b", "a#b", "a:\n  b: \"a#b\"\n", true, false},
		{"replace_dollar_sign_is_literal", "a:\n  b: old\n", "$.a.b", "a$b", "a:\n  b: a$b\n", true, false},

		// Path problems: an error, not a write to the wrong place.
		{"path_not_found_in_document", fmt.Sprintf(immichDoc, "old"), "$.oauth.missing", "new", "", false, true},
		{"path_index_out_of_range", fmt.Sprintf(matrixDoc, "old"), "$.upstream_oauth2.providers[1].client_secret", "new", "", false, true},
		{"path_points_to_map", "a:\n  b:\n    c: 1\n", "$.a.b", "new", "", false, true},
		{"path_points_to_null_value", "a:\n  b:\n", "$.a.b", "new", "", false, true},
		{"empty_document", "", "$.a.b", "new", "", false, true},
		{"scalar_root_document", "just a scalar", "$.a.b", "new", "", false, true},
		{"malformed_path", "a: 1\n", "$..", "new", "", false, true},

		// Document and secret problems.
		{"malformed_yaml_input", "a: [unclosed", "$.a", "new", "", false, true},
		{"empty_secret_rejected", fmt.Sprintf(immichDoc, "old"), "$.oauth.clientSecret", "", "", false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotDoc, gotChanged, err := SetSecretAtPath(tt.doc, tt.path, tt.secret)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got doc %q changed=%v", gotDoc, gotChanged)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if gotChanged != tt.wantChange {
				t.Fatalf("expected changed=%v, got %v", tt.wantChange, gotChanged)
			}
			if gotDoc != tt.wantDoc {
				t.Fatalf("expected doc %q, got %q", tt.wantDoc, gotDoc)
			}
		})
	}
}

// Test_SetSecretAtPath_fixedpoint pins that a patched document is a fixed
// point: re-running with the same source reports no change, so the sync
// converges after a single apply.
func Test_SetSecretAtPath_fixedpoint(t *testing.T) {
	for name, doc := range map[string]string{
		"matrix": fmt.Sprintf(matrixDoc, "old"),
		"immich": fmt.Sprintf(immichDoc, "old"),
	} {
		t.Run(name, func(t *testing.T) {
			path := "$.upstream_oauth2.providers[0].client_secret"
			if name == "immich" {
				path = "$.oauth.clientSecret"
			}
			updated, changed, err := SetSecretAtPath(doc, path, "newsecret")
			if err != nil {
				t.Fatalf("unexpected error replacing: %s", err)
			}
			if !changed {
				t.Fatalf("expected the first run to change the document")
			}
			stable, changed, err := SetSecretAtPath(updated, path, "newsecret")
			if err != nil {
				t.Fatalf("unexpected error re-running: %s", err)
			}
			if changed {
				t.Fatalf("expected the second run to be a no-op")
			}
			if stable != updated {
				t.Fatalf("expected the document to be stable, got %q", stable)
			}
		})
	}
}

// Test_SetSecretAtPath_only_secret_line_changes pins that a patch touches
// exactly the client secret field: every other line of the document is
// byte-identical to the input.
func Test_SetSecretAtPath_only_secret_line_changes(t *testing.T) {
	for name, doc := range map[string]string{
		"matrix": fmt.Sprintf(matrixDoc, "oldsecret"),
		"immich": fmt.Sprintf(immichDoc, "oldsecret"),
	} {
		t.Run(name, func(t *testing.T) {
			path := "$.upstream_oauth2.providers[0].client_secret"
			if name == "immich" {
				path = "$.oauth.clientSecret"
			}
			updated, changed, err := SetSecretAtPath(doc, path, "newsecret")
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if !changed {
				t.Fatalf("expected the document to change")
			}
			inLines := strings.Split(doc, "\n")
			outLines := strings.Split(updated, "\n")
			if len(inLines) != len(outLines) {
				t.Fatalf("expected the line count to be preserved, in=%d out=%d", len(inLines), len(outLines))
			}
			secretLine := "client_secret"
			if name == "immich" {
				secretLine = "clientSecret"
			}
			changedLines := 0
			for i := range inLines {
				if inLines[i] == outLines[i] {
					continue
				}
				changedLines++
				if !strings.Contains(inLines[i], secretLine) {
					t.Fatalf("line %d is not the secret line: %q -> %q", i+1, inLines[i], outLines[i])
				}
			}
			if changedLines != 1 {
				t.Fatalf("expected exactly one changed line, got %d", changedLines)
			}
		})
	}
}
