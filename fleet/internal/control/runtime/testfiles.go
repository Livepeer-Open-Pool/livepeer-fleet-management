package runtime

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

func toTestFile(f types.TestFile) contracts.TestFile {
	out := contracts.TestFile{ID: f.ID, Name: f.Name, ContentType: f.ContentType, Size: f.Size, Sample: f.Sample, About: f.About}
	if !f.CreatedAt.IsZero() {
		out.CreatedAt = f.CreatedAt.UTC().Format(time.RFC3339Nano)
	}
	return out
}

func (a *api) listTestFiles(w http.ResponseWriter, r *http.Request) {
	files, err := a.c.TestFiles(r.Context())
	if a.failed(w, err, "file") {
		return
	}
	out := contracts.TestFileList{Files: make([]contracts.TestFile, 0, len(files))}
	for _, f := range files {
		out.Files = append(out.Files, toTestFile(f))
	}
	reply(w, http.StatusOK, out)
}

// uploadTestFile keeps the file a browser's form sends as field "file".
func (a *api) uploadTestFile(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, types.MaxTestFileBytes+64<<10)
	file, header, err := r.FormFile("file")
	if err != nil {
		fail(w, http.StatusBadRequest, fmt.Sprintf("send the file as field \"file\" of a multipart form, at most %d MB: %v", types.MaxTestFileBytes>>20, err))
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, types.MaxTestFileBytes+1))
	if err != nil {
		fail(w, http.StatusBadRequest, "the file could not be read: "+err.Error())
		return
	}
	sum := sha256.Sum256(data)
	ctx := a.by(r, "test_file.upload", "sha256:"+hex.EncodeToString(sum[:]), fmt.Sprintf("%s, %d bytes", header.Filename, len(data)))
	f, err := a.c.SaveTestFile(ctx, header.Filename, header.Header.Get("Content-Type"), data)
	if a.failed(w, err, "file") {
		return
	}
	a.log.Info("a test file was uploaded", "event", "test_file_uploaded", "file", f.ID, "name", f.Name, "size", f.Size)
	reply(w, http.StatusCreated, toTestFile(f))
}

// testFileContent answers what is in a file, as the type it was uploaded as.
func (a *api) testFileContent(w http.ResponseWriter, r *http.Request) {
	content, err := a.c.TestFileContent(r.Context(), r.PathValue("id"))
	if a.failed(w, err, "file") {
		return
	}
	w.Header().Set("Content-Type", content.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": content.Name}))
	w.Header().Set("Content-Length", strconv.Itoa(len(content.Data)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(content.Data)
}
