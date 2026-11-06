package docscheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// doc is one markdown file, split into lines.
type doc struct {
	rel   string
	lines []string
	prose []bool // false for lines inside fenced code blocks
}

func readDoc(root, rel string) (*doc, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	text := strings.TrimSuffix(string(data), "\n")
	d := &doc{rel: rel, lines: strings.Split(text, "\n")}
	d.prose = make([]bool, len(d.lines))
	fence := ""
	for i, line := range d.lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case fence == "" && (strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")):
			fence = trimmed[:3]
		case fence != "" && strings.HasPrefix(trimmed, fence):
			fence = ""
		default:
			d.prose[i] = fence == ""
		}
	}
	return d, nil
}

var (
	inlineCode = regexp.MustCompile("`[^`]*`")
	codeSpan   = regexp.MustCompile("`([^`]+)`")
	linkRef    = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	heading    = regexp.MustCompile(`^#{1,6}\s+(.*?)\s*#*\s*$`)
	hasScheme  = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
)

// link is one markdown link in prose.
type link struct {
	line   int // 1-based
	text   string
	target string
}

func (d *doc) links() []link {
	var out []link
	for i, line := range d.lines {
		if !d.prose[i] {
			continue
		}
		for _, m := range linkRef.FindAllStringSubmatch(inlineCode.ReplaceAllString(line, ""), -1) {
			out = append(out, link{line: i + 1, text: m[1], target: m[2]})
		}
	}
	return out
}

// anchors are the fragment ids GitHub gives the document's headings: the text
// in lower case, punctuation dropped, spaces as hyphens, and a -1, -2 …
// suffix for repeats.
func (d *doc) anchors() map[string]bool {
	seen := map[string]int{}
	out := map[string]bool{}
	for i, line := range d.lines {
		m := heading.FindStringSubmatch(line)
		if !d.prose[i] || m == nil {
			continue
		}
		base := slug(m[1])
		id := base
		if n := seen[base]; n > 0 {
			id = base + "-" + itoa(n)
		}
		seen[base]++
		out[id] = true
	}
	return out
}

func slug(text string) string {
	text = linkRef.ReplaceAllString(text, "$1")
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	return b.String()
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}
