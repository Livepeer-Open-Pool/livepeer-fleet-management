package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// Ported from the fork's TestTestFilesAreKeptByTheirContent.
func TestTestFilesAreKeptByTheirContent(t *testing.T) {
	ctx := context.Background()
	c, s := control(t)
	now := time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC)
	c.Now = func() time.Time { return now }

	files, err := c.TestFiles(ctx)
	if err != nil || len(files) != 2 {
		t.Fatalf("fleet control starts with the two samples: %+v, %v", files, err)
	}
	if files[0].ID != "sample:speech.wav" || !files[0].Sample || files[0].Size < 50_000 || files[1].ID != "sample:image.png" {
		t.Fatalf("the samples: %+v", files)
	}
	if speech, err := c.TestFileContent(ctx, "sample:speech.wav"); err != nil || string(speech.Data[:4]) != "RIFF" {
		t.Fatalf("the speech sample: %v", err)
	}
	if picture, err := c.TestFileContent(ctx, "sample:image.png"); err != nil || string(picture.Data[:4]) != "\x89PNG" {
		t.Fatalf("the picture sample: %v", err)
	}

	clip, err := c.SaveTestFile(ctx, `C:\clips\spanish.mp3`, "audio/mpeg; rate=1", []byte("ID3 hola"))
	if err != nil {
		t.Fatal(err)
	}
	if !apptest.IsFileID(clip.ID) || !strings.HasPrefix(clip.ID, "sha256:") || clip.Name != "spanish.mp3" ||
		clip.ContentType != "audio/mpeg" || clip.Size != 8 || clip.Sample {
		t.Fatalf("only the file's own name and media type are kept: %+v", clip)
	}

	// The same content is the same file, whatever it is called the second time.
	again, err := c.SaveTestFile(ctx, "other-name.mp3", "audio/mpeg", []byte("ID3 hola"))
	if err != nil || again.ID != clip.ID || again.Name != "spanish.mp3" {
		t.Fatalf("again: %+v, %v", again, err)
	}
	if content, err := c.TestFileContent(ctx, clip.ID); err != nil || string(content.Data) != "ID3 hola" {
		t.Fatalf("its content: %v", err)
	}

	for name, try := range map[string]func() error{
		"an empty file": func() error { _, err := c.SaveTestFile(ctx, "empty.wav", "audio/wav", nil); return err },
		"a file too big": func() error {
			_, err := c.SaveTestFile(ctx, "big.wav", "audio/wav", make([]byte, types.MaxTestFileBytes+1))
			return err
		},
		"a file with no name": func() error { _, err := c.SaveTestFile(ctx, " ", "audio/wav", []byte("x")); return err },
		"a type that is not one": func() error {
			_, err := c.SaveTestFile(ctx, "x.bin", "not a type", []byte("x"))
			return err
		},
	} {
		if err := try(); !errors.Is(err, service.ErrInvalidFile) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := c.TestFile(ctx, "sha256:"+strings.Repeat("0", 64)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a file never uploaded: %v", err)
	}

	// A test names only files fleet control has.
	if err := s.PutDeployment(ctx, types.Deployment{ID: "flux-edit", Capability: "image", Mode: types.SingleShot, Capacity: 1, PriceUSD: "1",
		PriceUnit: types.PerRequest}); err != nil {
		t.Fatal(err)
	}
	upload := func(file string) apptest.Test {
		return apptest.Test{Method: "POST", Path: "/v1/images/edits", BodyKind: apptest.BodyForm, ExpectStatus: 200, TimeoutMs: 1000,
			Parts: []apptest.Part{{Name: "image", File: file}}}
	}
	if _, err := c.PutTest(ctx, "flux-edit", upload("sha256:"+strings.Repeat("0", 64))); !errors.Is(err, apptest.ErrInvalid) ||
		!strings.Contains(err.Error(), `upload field "image" names a file fleet control does not have; upload it again`) {
		t.Fatalf("a test naming a file fleet control does not have: %v", err)
	}

	// A file a test names is kept; one that no test names goes once it is a day old.
	used, err := c.SaveTestFile(ctx, "used.png", "image/png", []byte("\x89PNG used"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.PutTest(ctx, "flux-edit", upload(used.ID)); err != nil {
		t.Fatal(err)
	}
	now = now.Add(25 * time.Hour)
	fresh, err := c.SaveTestFile(ctx, "fresh.png", "image/png", []byte("\x89PNG fresh"))
	if err != nil {
		t.Fatal(err)
	}
	files, err = c.TestFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, f := range files {
		ids[f.ID] = true
	}
	if len(ids) != 4 || !ids["sample:speech.wav"] || !ids["sample:image.png"] || !ids[used.ID] || !ids[fresh.ID] {
		t.Fatalf("kept %v", ids)
	}
}
