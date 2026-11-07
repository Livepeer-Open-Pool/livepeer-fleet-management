package types

import "time"

// MaxTestFileBytes is the largest file a test may upload.
const MaxTestFileBytes = 5 << 20

// TestFile is a file a deployment's test can upload: a sample fleet control
// comes with, or one the operator uploaded, named by its content so the
// same file has the same id wherever it is.
type TestFile struct {
	ID          string // sample:<name>, or sha256:<hex> of the content
	Name        string // the file's own name, which an upload sends it as
	ContentType string // its media type, without parameters
	Size        int64
	Sample      bool
	About       string    // what a sample is
	CreatedAt   time.Time // when it was uploaded; zero for a sample
}

// TestFileContent is a file with what is in it.
type TestFileContent struct {
	TestFile
	Data []byte
}
