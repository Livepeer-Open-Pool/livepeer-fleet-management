package service

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"path"
	"strings"
	"time"
	"unicode"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// A test that uploads something needs a file to upload. Fleet control holds
// two kinds: samples it comes with, and files the operator uploaded. A file
// is named by its content, so the same file has the same id everywhere and
// a test copied to another fleet control still names it.

// ErrInvalidFile is the error every file that cannot be kept wraps.
var ErrInvalidFile = errors.New("the file cannot be kept")

// unusedTestFileAge is how long an uploaded file no test names is kept:
// long enough to finish the test it was uploaded for.
const unusedTestFileAge = 24 * time.Hour

//go:embed samples
var sampleFiles embed.FS

// samples are the files fleet control comes with, in the order they are listed.
var samples = []types.TestFile{
	{ID: "sample:speech.wav", Name: "speech.wav", ContentType: "audio/wav", Sample: true, About: "A spoken sentence in English, four seconds long"},
	{ID: "sample:image.png", Name: "image.png", ContentType: "image/png", Sample: true, About: "A 256 × 256 picture"},
}

func sample(id string) (types.TestFileContent, bool) {
	for _, s := range samples {
		if s.ID != id {
			continue
		}
		data, err := sampleFiles.ReadFile(path.Join("samples", s.Name))
		if err != nil {
			return types.TestFileContent{}, false
		}
		s.Size = int64(len(data))
		return types.TestFileContent{TestFile: s, Data: data}, true
	}
	return types.TestFileContent{}, false
}

// TestFiles answers the samples, then the uploaded files, newest first.
func (c *Control) TestFiles(ctx context.Context) ([]types.TestFile, error) {
	out := make([]types.TestFile, 0, len(samples))
	for _, s := range samples {
		if content, ok := sample(s.ID); ok {
			out = append(out, content.TestFile)
		}
	}
	uploads, err := c.store.TestFiles(ctx)
	return append(out, uploads...), err
}

// TestFile answers a file by its id: store.ErrNotFound when there is none.
func (c *Control) TestFile(ctx context.Context, id string) (types.TestFile, error) {
	content, err := c.TestFileContent(ctx, id)
	return content.TestFile, err
}

// TestFileContent answers a file and what is in it.
func (c *Control) TestFileContent(ctx context.Context, id string) (types.TestFileContent, error) {
	if s, ok := sample(id); ok {
		return s, nil
	}
	if !strings.HasPrefix(id, "sha256:") {
		return types.TestFileContent{}, store.ErrNotFound
	}
	return c.store.TestFileContent(ctx, id)
}

// SaveTestFile keeps an uploaded file, named by its content: the same
// content is the same file, whatever it was called. Only the file's own
// name and its media type are kept. Uploads no test names are dropped once
// they are a day old.
func (c *Control) SaveTestFile(ctx context.Context, name, contentType string, data []byte) (types.TestFile, error) {
	// A browser may send the name with the path it came from, on any system.
	name = strings.TrimSpace(path.Base(strings.ReplaceAll(name, `\`, "/")))
	if name == "" || name == "." || name == "/" || len(name) > 255 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return types.TestFile{}, fmt.Errorf("%w: it needs a name", ErrInvalidFile)
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.Contains(mediaType, "/") {
		return types.TestFile{}, fmt.Errorf("%w: its type %q is not a media type, such as audio/mpeg", ErrInvalidFile, contentType)
	}
	switch {
	case len(data) == 0:
		return types.TestFile{}, fmt.Errorf("%w: the file is empty", ErrInvalidFile)
	case len(data) > types.MaxTestFileBytes:
		return types.TestFile{}, fmt.Errorf("%w: a file is at most %d MB", ErrInvalidFile, types.MaxTestFileBytes>>20)
	}
	sum := sha256.Sum256(data)
	now := c.Now()
	f, err := c.store.SaveTestFile(ctx, types.TestFile{ID: "sha256:" + hex.EncodeToString(sum[:]), Name: name, ContentType: mediaType,
		Size: int64(len(data)), CreatedAt: now}, data)
	if err != nil {
		return types.TestFile{}, err
	}
	return f, c.store.DropUnusedTestFiles(ctx, now.Add(-unusedTestFileAge))
}

// testFilesExist checks that every file a test names is one fleet control has.
func (c *Control) testFilesExist(ctx context.Context, t apptest.Test) error {
	for _, p := range t.Parts {
		if p.File == "" {
			continue
		}
		if _, err := c.TestFile(ctx, p.File); errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("%w: upload field %q names a file fleet control does not have; upload it again", apptest.ErrInvalid, p.Name)
		} else if err != nil {
			return err
		}
	}
	return nil
}
