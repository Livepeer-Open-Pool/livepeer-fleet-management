package types

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Answer is what an app answered a test with.
type Answer struct {
	Status      int
	ContentType string
	// Body is the answer, or its start when the answer was longer than a
	// test reads.
	Body []byte
	// Tail is the answer's end when Body is only its start.
	Tail []byte
	// Size is the whole answer's length.
	Size int64
}

// Check holds an answer against what the test expects. It returns what is
// wrong with the answer, or nothing when it passes.
func (t Test) Check(a Answer) string {
	if a.Status != t.ExpectStatus {
		return fmt.Sprintf("answered %d, expected %d: %s", a.Status, t.ExpectStatus, a.describe())
	}
	if t.ExpectContentType != "" {
		got := a.mediaType()
		if !strings.HasPrefix(got, t.ExpectContentType) {
			if got == "" {
				got = "no type"
			}
			return fmt.Sprintf("answer is %s, expected %s", got, t.ExpectContentType)
		}
	}
	if a.Size < t.ExpectMinBytes {
		return fmt.Sprintf("answer is %s, expected at least %s", formatBytes(a.Size), formatBytes(t.ExpectMinBytes))
	}
	for _, want := range t.ExpectContains {
		if !bytes.Contains(a.Body, []byte(want)) {
			return fmt.Sprintf("answer does not contain %q: %s", want, a.describe())
		}
	}
	if len(t.ExpectJSON) > 0 {
		if a.Size > int64(len(a.Body)) {
			return fmt.Sprintf("answer is %s, too long to read as JSON", formatBytes(a.Size))
		}
		decoder := json.NewDecoder(bytes.NewReader(a.Body))
		decoder.UseNumber()
		var doc any
		if err := decoder.Decode(&doc); err != nil {
			return fmt.Sprintf("answer is not JSON: %s", a.describe())
		}
		for _, check := range t.ExpectJSON {
			if problem := check.problem(doc); problem != "" {
				return problem + ": " + a.describe()
			}
		}
	}
	if t.ExpectStream.MinEvents > 0 {
		if problem := t.ExpectStream.problem(a); problem != "" {
			return problem
		}
	}
	return ""
}

func (a Answer) mediaType() string {
	media, _, err := mime.ParseMediaType(a.ContentType)
	if err != nil {
		return strings.ToLower(strings.TrimSpace(a.ContentType))
	}
	return media
}

// describe is the start of an answer a person can read, or what kind of
// thing the answer is when it is not text.
func (a Answer) describe() string {
	if a.Size == 0 {
		return "an empty answer"
	}
	start := a.Body
	if len(start) > 600 {
		start = start[:600]
		// The cut can land inside a character; that alone does not make it binary.
		for trimmed := 0; trimmed < utf8.UTFMax && !utf8.Valid(start); trimmed++ {
			start = start[:len(start)-1]
		}
	}
	if utf8.Valid(start) && bytes.IndexFunc(start, func(r rune) bool { return unicode.IsControl(r) && !unicode.IsSpace(r) }) < 0 {
		text := strings.TrimSpace(string(start))
		if utf8.RuneCountInString(text) > 200 {
			text = string([]rune(text)[:200]) + "…"
		}
		return text
	}
	kind := a.mediaType()
	if kind == "" {
		kind = "data that is not text"
	}
	return fmt.Sprintf("%s, %s", kind, formatBytes(a.Size))
}

func formatBytes(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d bytes", n)
	case n < 1000*1000:
		return fmt.Sprintf("%.1f kB", float64(n)/1000)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1000*1000))
	}
}

// A step of a JSON path: a name in an object or a position in a list.
type pathStep struct {
	name  string
	index int
	list  bool
}

// parsePath reads a path such as data[0].embedding or choices.0.message.
func parsePath(path string) ([]pathStep, error) {
	if path == "" {
		return nil, fmt.Errorf("a path is needed, such as text or data[0].embedding")
	}
	var steps []pathStep
	for _, segment := range strings.Split(path, ".") {
		name, rest, _ := strings.Cut(segment, "[")
		if name != "" {
			if n, err := strconv.Atoi(name); err == nil && n >= 0 {
				steps = append(steps, pathStep{index: n, list: true})
			} else {
				steps = append(steps, pathStep{name: name})
			}
		} else if rest == "" {
			return nil, fmt.Errorf("the path has an empty step")
		}
		for rest != "" {
			number, after, closed := strings.Cut(rest, "]")
			n, err := strconv.Atoi(number)
			if !closed || err != nil || n < 0 {
				return nil, fmt.Errorf("a position is a number in brackets, as in [0]")
			}
			steps = append(steps, pathStep{index: n, list: true})
			if after == "" {
				break
			}
			if !strings.HasPrefix(after, "[") {
				return nil, fmt.Errorf("after a position comes a dot or another position")
			}
			rest = after[1:]
		}
	}
	return steps, nil
}

// at follows the path into doc.
func at(doc any, steps []pathStep) (any, bool) {
	for _, step := range steps {
		switch node := doc.(type) {
		case map[string]any:
			key := step.name
			if step.list {
				key = strconv.Itoa(step.index)
			}
			next, ok := node[key]
			if !ok {
				return nil, false
			}
			doc = next
		case []any:
			if !step.list || step.index >= len(node) {
				return nil, false
			}
			doc = node[step.index]
		default:
			return nil, false
		}
	}
	return doc, true
}

func (c ValueCheck) problem(doc any) string {
	steps, err := parsePath(c.Path)
	if err != nil {
		return fmt.Sprintf("JSON check %q cannot be read", c.Path)
	}
	value, found := at(doc, steps)
	if !found || value == nil {
		return fmt.Sprintf("answer has no %s", c.Path)
	}
	switch c.Is {
	case NotEmpty:
		empty := false
		switch v := value.(type) {
		case string:
			empty = strings.TrimSpace(v) == ""
		case []any:
			empty = len(v) == 0
		case map[string]any:
			empty = len(v) == 0
		}
		if empty {
			return fmt.Sprintf("answer's %s is empty", c.Path)
		}
	case Equal:
		var got string
		switch v := value.(type) {
		case string:
			got = v
		case json.Number:
			got = v.String()
		case bool:
			got = strconv.FormatBool(v)
		default:
			return fmt.Sprintf("answer's %s is not a text, a number or true/false", c.Path)
		}
		if got != c.Value {
			return fmt.Sprintf("answer's %s is %q, expected %q", c.Path, got, c.Value)
		}
	}
	return ""
}

// streamEvents returns the data of each server-sent event in text.
func streamEvents(text []byte) []string {
	var events []string
	var data []string
	flush := func() {
		if len(data) > 0 {
			events = append(events, strings.Join(data, "\n"))
			data = nil
		}
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(text), "\r\n", "\n"), "\n") {
		if line == "" {
			flush()
			continue
		}
		if value, ok := strings.CutPrefix(line, "data:"); ok {
			data = append(data, strings.TrimPrefix(value, " "))
		}
	}
	flush()
	return events
}

func (c StreamCheck) problem(a Answer) string {
	events := streamEvents(a.Body)
	if len(events) < c.MinEvents {
		if len(events) == 0 {
			return "answer is not a stream of events: " + a.describe()
		}
		return fmt.Sprintf("the stream had %d events, expected at least %d", len(events), c.MinEvents)
	}
	if c.LastContains == "" {
		return ""
	}
	last := events[len(events)-1]
	if a.Size > int64(len(a.Body)) {
		// Only the stream's start was kept whole; its end is in the tail.
		ending := streamEvents(a.Tail)
		if len(ending) == 0 {
			return "the stream's last event could not be read"
		}
		last = ending[len(ending)-1]
	}
	if !strings.Contains(last, c.LastContains) {
		if utf8.RuneCountInString(last) > 120 {
			last = string([]rune(last)[:120]) + "…"
		}
		return fmt.Sprintf("the stream's last event does not contain %q: %s", c.LastContains, last)
	}
	return ""
}
