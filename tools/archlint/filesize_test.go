package archlint_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/archlint"
)

// The fixtures use small limits so they stay readable: code may have 10 lines,
// tests 15. Generated files have no limit.
func TestFileSize(t *testing.T) {
	setFlag(t, "max-lines", "10")
	setFlag(t, "max-test-lines", "15")
	analysistest.Run(t, analysistest.TestData(), archlint.FileSize, "filesize.example/m/...")
}

func setFlag(t *testing.T, name, value string) {
	t.Helper()
	flag := archlint.FileSize.Flags.Lookup(name)
	if flag == nil {
		t.Fatalf("FileSize has no -%s flag", name)
	}
	previous := flag.Value.String()
	if err := flag.Value.Set(value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = flag.Value.Set(previous) })
}
