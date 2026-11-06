package docscheck

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// checkLinks reports links to files that do not exist and anchors that no
// heading makes.
func (c *checker) checkLinks(d *doc) {
	for _, l := range d.links() {
		if hasScheme.MatchString(l.target) || strings.HasPrefix(l.target, "//") {
			continue // another site, or mail
		}
		rawPath, anchor, _ := strings.Cut(l.target, "#")
		targetPath, err := url.PathUnescape(rawPath)
		if err != nil {
			targetPath = rawPath
		}
		target := d.rel
		if targetPath != "" {
			target = path.Clean(path.Join(path.Dir(d.rel), targetPath))
		}
		if !c.exists(target) {
			c.report(d.rel, l.line, "links", "[%s](%s) points to %s, which does not exist. Fix the path or remove the link.", l.text, l.target, target)
			continue
		}
		if anchor == "" || !strings.HasSuffix(target, ".md") {
			continue
		}
		if !c.anchorsOf(target)[anchor] {
			c.report(d.rel, l.line, "links", "%s has no heading that makes #%s. An anchor is a heading's text in lower case, punctuation dropped, spaces as hyphens.", target, anchor)
		}
	}
}

func (c *checker) exists(rel string) bool {
	if strings.HasPrefix(rel, "../") || rel == ".." {
		return false
	}
	_, err := os.Stat(filepath.Join(c.root, filepath.FromSlash(rel)))
	return err == nil
}

// anchorsOf reads a target's headings, including targets this checker does
// not otherwise check, such as references.
func (c *checker) anchorsOf(rel string) map[string]bool {
	if d, ok := c.docs[rel]; ok {
		return d.anchors()
	}
	d, err := readDoc(c.root, rel)
	if err != nil {
		return nil
	}
	return d.anchors()
}
