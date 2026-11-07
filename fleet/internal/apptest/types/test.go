// Package types holds a deployment's test: a request an operator writes for a
// deployment's app, and what a good answer to it looks like. Fleet control
// keeps each deployment's test; relays send it to every server that serves
// the deployment and hold the answer against it.
package types

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What a test's request carries.
const (
	// BodyNone sends no body.
	BodyNone = "none"
	// BodyJSON sends Body, which is JSON, as application/json.
	BodyJSON = "json"
	// BodyText sends Body as it is; its type is whatever Headers say.
	BodyText = "text"
	// BodyForm sends Parts as multipart/form-data: an upload.
	BodyForm = "form"
)

// What a ValueCheck asks of the value at its path.
const (
	// Present: the value is there and not null.
	Present = "present"
	// NotEmpty: it is there and is not null, "", [] or {}.
	NotEmpty = "not_empty"
	// Equal: it is the text, number or true/false given as Value.
	Equal = "equal"
)

// Limits on a test's size, so a test is always something a person can read.
const (
	MaxBody      = 256 << 10
	MaxChecks    = 20
	MaxTimeoutMs = 5 * 60 * 1000
	// An upload field's name and text, in characters.
	MaxPartName  = 100
	MaxPartValue = 1000
)

// ErrInvalid is the error every test that does not hold wraps.
var ErrInvalid = errors.New("the test does not hold")

// Test is a request to a deployment's app, and what a good answer to it
// looks like.
type Test struct {
	Method  string   `json:"method"`
	Path    string   `json:"path"`
	Headers []Header `json:"headers"`
	// BodyKind is what the request carries: none, json or text.
	BodyKind string `json:"body_kind"`
	// Body is the request's body when it is json or text.
	Body string `json:"body"`
	// Parts are the fields of an upload, in order; empty for any other body.
	Parts []Part `json:"parts"`
	// ExpectStatus is the status a good answer has.
	ExpectStatus int `json:"expect_status"`
	// ExpectContentType is what a good answer's type starts with, such as
	// audio/ or application/json; empty asks nothing of it.
	ExpectContentType string `json:"expect_content_type"`
	// ExpectContains are strings a good answer's body contains.
	ExpectContains []string `json:"expect_contains"`
	// ExpectJSON are checks on values in a good answer's JSON.
	ExpectJSON []ValueCheck `json:"expect_json"`
	// ExpectMinBytes is the least a good answer's body is long.
	ExpectMinBytes int64 `json:"expect_min_bytes"`
	// ExpectStream asks that the answer is a stream of events that ended;
	// with MinEvents 0 it asks nothing.
	ExpectStream StreamCheck `json:"expect_stream"`
	// TimeoutMs is how long a good answer may take.
	TimeoutMs int `json:"timeout_ms"`
}

// Defined says whether there is a test: the zero Test asks nothing.
func (t Test) Defined() bool { return t.Path != "" }

// Part is one field of an upload: a text value, or a file fleet control
// keeps, which relays fetch before they send the test.
type Part struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	// File names a file by its id: sample:<name> for one fleet control
	// comes with, sha256:<hex> for one the operator uploaded. Empty for a
	// text field.
	File string `json:"file"`
}

// fileID is how a file is named: a sample's name, or an upload's content.
var fileID = regexp.MustCompile(`^(sample:[A-Za-z0-9._-]{1,64}|sha256:[0-9a-f]{64})$`)

// IsFileID says whether id names a file as a test's field does.
func IsFileID(id string) bool { return fileID.MatchString(id) }

// Files answers the files an upload names, in order, each once.
func (t Test) Files() []string {
	var files []string
	for _, p := range t.Parts {
		if p.File != "" && !slices.Contains(files, p.File) {
			files = append(files, p.File)
		}
	}
	return files
}

// Header is one header of a test's request.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ValueCheck asks something of one value in a JSON answer.
type ValueCheck struct {
	// Path leads to the value: names joined by dots, positions in brackets,
	// as in data[0].embedding.
	Path  string `json:"path"`
	Is    string `json:"is"`
	Value string `json:"value"`
}

// StreamCheck asks that the answer is a stream of server-sent events that
// ran to its end.
type StreamCheck struct {
	// MinEvents is how many events the stream must have at least; 0 asks
	// for no stream.
	MinEvents int `json:"min_events"`
	// LastContains is text the stream's last event must contain, such as
	// [DONE]; empty asks nothing of it.
	LastContains string `json:"last_contains"`
}

var (
	methods    = map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true}
	headerName = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

// Normalize checks a test and returns it in the one form it is kept in. The
// error it returns, if any, wraps ErrInvalid and says what to change.
func (t Test) Normalize() (Test, error) {
	t.Method = strings.ToUpper(strings.TrimSpace(t.Method))
	if t.Method == "" {
		t.Method = "GET"
	}
	if !methods[t.Method] {
		return t, invalid("its method must be GET, POST, PUT, PATCH or DELETE")
	}
	if !strings.HasPrefix(t.Path, "/") {
		return t, invalid("its path must start with /")
	}
	if t.ExpectStatus < 100 || t.ExpectStatus > 599 {
		return t, invalid("it must expect an HTTP status between 100 and 599")
	}
	if t.TimeoutMs < 1 || t.TimeoutMs > MaxTimeoutMs {
		return t, invalid("its time limit must be from 1 ms to 5 minutes")
	}
	if err := t.normalizeRequest(); err != nil {
		return t, err
	}
	if err := t.normalizeChecks(); err != nil {
		return t, err
	}
	return t, nil
}

// normalizeRequest checks the request's headers and body.
func (t *Test) normalizeRequest() error {
	if len(t.Headers) > MaxChecks {
		return invalid("its request has at most %d headers", MaxChecks)
	}
	headers := make([]Header, len(t.Headers))
	for i, h := range t.Headers {
		name, value := strings.TrimSpace(h.Name), strings.TrimSpace(h.Value)
		if name == "" {
			return invalid("every header needs a name")
		}
		if !headerName.MatchString(name) {
			return invalid("header %q is not a header name", name)
		}
		if strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) && r != '\t' }) >= 0 {
			return invalid("header %q has a control character in its value", name)
		}
		headers[i] = Header{Name: http.CanonicalHeaderKey(name), Value: value}
	}
	t.Headers = headers

	switch {
	case t.BodyKind == "" && t.Body != "":
		t.BodyKind = BodyText
	case t.BodyKind == "":
		t.BodyKind = BodyNone
	}
	switch t.BodyKind {
	case BodyNone:
		t.Body, t.Parts = "", []Part{}
	case BodyJSON, BodyText:
		t.Parts = []Part{}
		if len(t.Body) > MaxBody {
			return invalid("its body must be at most %d kB", MaxBody>>10)
		}
		if t.BodyKind == BodyJSON && !json.Valid([]byte(t.Body)) {
			return invalid("its body is not valid JSON")
		}
	case BodyForm:
		t.Body = ""
		return t.normalizeParts()
	default:
		return invalid("its body must be none, json, text or form")
	}
	return nil
}

// normalizeParts checks an upload's fields.
func (t *Test) normalizeParts() error {
	if len(t.Parts) == 0 {
		return invalid("an upload needs at least one field")
	}
	if len(t.Parts) > MaxChecks {
		return invalid("an upload has at most %d fields", MaxChecks)
	}
	parts := make([]Part, len(t.Parts))
	for i, p := range t.Parts {
		p.Name, p.File = strings.TrimSpace(p.Name), strings.TrimSpace(p.File)
		if p.Name == "" || strings.IndexFunc(p.Name, unicode.IsControl) >= 0 {
			return invalid("every field of an upload needs a name")
		}
		if utf8.RuneCountInString(p.Name) > MaxPartName {
			return invalid("the name of an upload field is at most %d characters", MaxPartName)
		}
		if utf8.RuneCountInString(p.Value) > MaxPartValue {
			return invalid("upload field %q has at most %d characters of text", p.Name, MaxPartValue)
		}
		if p.File != "" {
			if p.Value != "" {
				return invalid("upload field %q is a file or a text, not both", p.Name)
			}
			if !IsFileID(p.File) {
				return invalid("upload field %q names no file: a file is sample:<name> or sha256:<64 hex digits>", p.Name)
			}
		}
		parts[i] = p
	}
	t.Parts = parts
	return nil
}

// normalizeChecks checks what the test asks of an answer.
func (t *Test) normalizeChecks() error {
	t.ExpectContentType = strings.ToLower(strings.TrimSpace(t.ExpectContentType))
	if t.ExpectMinBytes < 0 {
		return invalid("the answer's least size must not be negative")
	}
	if len(t.ExpectJSON) > MaxChecks || len(t.ExpectContains) > MaxChecks {
		return invalid("a test has at most %d checks of a kind", MaxChecks)
	}
	checks := make([]ValueCheck, len(t.ExpectJSON))
	for i, c := range t.ExpectJSON {
		c.Path = strings.TrimSpace(c.Path)
		if _, err := parsePath(c.Path); err != nil {
			return invalid("JSON check %q: %v", c.Path, err)
		}
		switch c.Is {
		case Present, NotEmpty:
			c.Value = ""
		case Equal:
		default:
			return invalid("JSON check %q must ask for present, not_empty or equal", c.Path)
		}
		checks[i] = c
	}
	t.ExpectJSON = checks
	if t.ExpectContains == nil {
		t.ExpectContains = []string{}
	}
	if t.ExpectStream.MinEvents < 0 {
		return invalid("a stream's least number of events must not be negative")
	}
	if t.ExpectStream.LastContains != "" && t.ExpectStream.MinEvents == 0 {
		t.ExpectStream.MinEvents = 1 // asking of the last event asks for a stream
	}
	return nil
}
