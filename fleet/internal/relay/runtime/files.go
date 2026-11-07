package runtime

import (
	"context"
	"sync"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// Files is where the prober fetches a test's files: fleet control.
type Files interface {
	TestFile(ctx context.Context, id string) (types.TestFile, error)
}

// KeepFiles fetches each file from source once and keeps it: a file is
// named by its content, or is a sample fleet control comes with, so it
// never changes.
func KeepFiles(source Files) Files { return &kept{source: source, files: map[string]types.TestFile{}} }

type kept struct {
	source Files
	mu     sync.Mutex
	files  map[string]types.TestFile
}

func (k *kept) TestFile(ctx context.Context, id string) (types.TestFile, error) {
	k.mu.Lock()
	f, ok := k.files[id]
	k.mu.Unlock()
	if ok {
		return f, nil
	}
	f, err := k.source.TestFile(ctx, id)
	if err != nil {
		return f, err
	}
	k.mu.Lock()
	k.files[id] = f
	k.mu.Unlock()
	return f, nil
}
