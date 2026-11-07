package contractgen_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// TestEveryAPIDocumentIsValid loads each of the repository's OpenAPI
// documents, the Control API's and the pool API's, resolving the schemas they
// refer to in contracts/schemas, and validates it.
func TestEveryAPIDocumentIsValid(t *testing.T) {
	docs, err := filepath.Glob(filepath.Join("..", "..", "contracts", "openapi", "*.yaml"))
	if err != nil || len(docs) < 2 {
		t.Fatalf("want the Control API's and the pool API's documents, found %v (%v)", docs, err)
	}
	for _, path := range docs {
		loader := openapi3.NewLoader()
		loader.IsExternalRefsAllowed = true
		doc, err := loader.LoadFromFile(path)
		if err != nil {
			t.Errorf("%s does not load: %v", path, err)
			continue
		}
		if err := doc.Validate(context.Background()); err != nil {
			t.Errorf("%s is not valid OpenAPI: %v", path, err)
		}
	}
}
