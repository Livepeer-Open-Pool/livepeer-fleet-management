package contractgen_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// TestControlAPIIsValid loads the repository's OpenAPI document, resolving the
// schemas it refers to in contracts/schemas, and validates it.
func TestControlAPIIsValid(t *testing.T) {
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true
	doc, err := loader.LoadFromFile(filepath.Join("..", "..", "contracts", "openapi", "control-api.yaml"))
	if err != nil {
		t.Fatalf("contracts/openapi/control-api.yaml does not load: %v", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("contracts/openapi/control-api.yaml is not valid OpenAPI: %v", err)
	}
}
