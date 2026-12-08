package keycloakhelper

import (
	"fmt"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
)

// SetSecretAtPath replaces the value at the given YAML path in doc with
// newSecret. It parses the document with comment preservation, navigates to
// the configured path, verifies the path exists, compares the current value
// and — only if it differs — replaces it via the library's value-to-node
// conversion and re-serializes. The secret is always passed as data, never
// interpolated into query text.
//
// It returns the patched document and a changed flag. It returns an error if
// the document is not valid YAML, the path does not exist in the document,
// the path does not point to a string scalar, or newSecret is empty. When
// nothing changed, the document is returned byte-identical.
func SetSecretAtPath(doc string, pathExpr string, newSecret string) (string, bool, error) {
	if newSecret == "" {
		return "", false, fmt.Errorf("client secret is empty")
	}

	file, err := parser.ParseBytes([]byte(doc), parser.ParseComments)
	if err != nil {
		return "", false, fmt.Errorf("parsing document: %w", err)
	}

	path, err := yaml.PathString(pathExpr)
	if err != nil {
		return "", false, fmt.Errorf("parsing path %q: %w", pathExpr, err)
	}

	node, err := path.FilterFile(file)
	if err != nil {
		return "", false, fmt.Errorf("path %q not found in document: %w", pathExpr, err)
	}
	current, ok := node.(*ast.StringNode)
	if !ok {
		return "", false, fmt.Errorf("path %q does not point to a string scalar (got %s)", pathExpr, node.Type())
	}
	if current.Value == newSecret {
		return doc, false, nil
	}

	newNode, err := yaml.ValueToNode(newSecret)
	if err != nil {
		return "", false, fmt.Errorf("converting secret to YAML node: %w", err)
	}
	// Preserve a trailing comment on the secret line, so the effective diff
	// of a sync stays limited to the secret value itself.
	if cm := current.GetComment(); cm != nil {
		if err := newNode.SetComment(cm); err != nil {
			return "", false, fmt.Errorf("preserving line comment: %w", err)
		}
	}
	if err := path.ReplaceWithNode(file, newNode); err != nil {
		return "", false, fmt.Errorf("replacing value at path %q: %w", pathExpr, err)
	}
	return file.String(), true, nil
}
