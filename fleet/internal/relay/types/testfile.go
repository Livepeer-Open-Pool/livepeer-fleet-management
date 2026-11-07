package types

// TestFile is a file a deployment's test uploads, as a relay fetches it
// from fleet control: what to call it, its type, and what is in it.
type TestFile struct {
	Name        string
	ContentType string
	Data        []byte
}
