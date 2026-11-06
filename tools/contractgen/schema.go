package contractgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// schema is one contract: a JSON object type, from one file.
type schema struct {
	file        string
	title       string
	description string
	fields      []field
}

// field is one property of a contract. Every field is required.
type field struct {
	name        string // the JSON name
	description string
	kind        string // string, integer, boolean, ref, array (of contracts) or strings (a list of strings)
	pattern     string
	enum        []string
	format      string
	min, max    *int64
	ref         string // the referenced schema's title, for ref and array
}

var (
	schemaKeys   = set("title", "description", "type", "required", "properties", "$comment")
	propertyKeys = set("type", "description", "pattern", "enum", "format", "minimum", "maximum", "items", "$ref", "$comment")
	pascalCase   = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
)

// load reads every *.schema.json in dir and resolves references between them.
func load(dir string) ([]*schema, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.schema.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	byFile := map[string]*schema{}
	var all []*schema
	for _, path := range files {
		s, err := loadFile(path)
		if err != nil {
			return nil, err
		}
		byFile[s.file] = s
		all = append(all, s)
	}
	for _, s := range all {
		for i, f := range s.fields {
			if f.ref == "" {
				continue
			}
			target, ok := byFile[f.ref]
			if !ok {
				return nil, fmt.Errorf("%s: %s.%s refers to %s, which does not exist", s.file, s.title, f.name, f.ref)
			}
			s.fields[i].ref = target.title
		}
	}
	return all, nil
}

func loadFile(path string) (*schema, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := &schema{file: filepath.Base(path)}
	fail := func(format string, args ...any) error { return fmt.Errorf(s.file+": "+format, args...) }

	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, fail("not a JSON object: %v", err)
	}
	for key := range top {
		if !schemaKeys[key] {
			return nil, fail("uses %q at the top level, which the generator does not support", key)
		}
	}
	var kind string
	var required []string
	_ = json.Unmarshal(top["title"], &s.title)
	_ = json.Unmarshal(top["description"], &s.description)
	_ = json.Unmarshal(top["type"], &kind)
	_ = json.Unmarshal(top["required"], &required)
	if !pascalCase.MatchString(s.title) {
		return nil, fail("title %q must be a PascalCase name, such as UsageRecord", s.title)
	}
	if kind != "object" {
		return nil, fail("%s must have type object", s.title)
	}
	names, props, err := orderedObject(top["properties"])
	if err != nil {
		return nil, fail("%s.properties: %v", s.title, err)
	}
	for _, name := range names {
		if !contains(required, name) {
			return nil, fail("%s.%s is not required; every field of a contract is required. Add it to required, or teach tools/contractgen optional fields", s.title, name)
		}
		f, err := parseField(name, props[name])
		if err != nil {
			return nil, fail("%s.%s %v", s.title, name, err)
		}
		s.fields = append(s.fields, f)
	}
	return s, nil
}

func parseField(name string, raw json.RawMessage) (field, error) {
	f := field{name: name}
	var p map[string]json.RawMessage
	if err := json.Unmarshal(raw, &p); err != nil {
		return f, fmt.Errorf("is not a JSON object")
	}
	for key := range p {
		if !propertyKeys[key] {
			return f, fmt.Errorf("uses %q, which the generator does not support. Remove it, or teach tools/contractgen to generate it in Go and Zod", key)
		}
	}
	var ref string
	_ = json.Unmarshal(p["description"], &f.description)
	_ = json.Unmarshal(p["type"], &f.kind)
	_ = json.Unmarshal(p["pattern"], &f.pattern)
	_ = json.Unmarshal(p["enum"], &f.enum)
	_ = json.Unmarshal(p["format"], &f.format)
	_ = json.Unmarshal(p["$ref"], &ref)
	if p["minimum"] != nil {
		f.min = new(int64)
		_ = json.Unmarshal(p["minimum"], f.min)
	}
	if p["maximum"] != nil {
		f.max = new(int64)
		_ = json.Unmarshal(p["maximum"], f.max)
	}
	switch {
	case ref != "":
		f.kind, f.ref = "ref", ref
	case f.kind == "array":
		var items map[string]json.RawMessage
		if err := json.Unmarshal(p["items"], &items); err != nil {
			return f, fmt.Errorf("is an array without items")
		}
		if len(items) == 1 && items["$ref"] != nil {
			_ = json.Unmarshal(items["$ref"], &f.ref)
			break
		}
		return stringList(f, items)
	case f.kind == "string":
		if f.pattern == "" && f.enum == nil && f.format == "" {
			return f, fmt.Errorf("is a string without pattern, enum or format. Say what a valid value looks like")
		}
		if f.format != "" && f.format != "date-time" {
			return f, fmt.Errorf("has format %q; only date-time is supported", f.format)
		}
		if f.pattern != "" {
			if _, err := regexp.Compile(f.pattern); err != nil {
				return f, fmt.Errorf("has a pattern Go cannot compile: %v", err)
			}
		}
	case f.kind == "integer", f.kind == "boolean":
	default:
		return f, fmt.Errorf("has type %q; use string, integer, boolean, array or $ref", f.kind)
	}
	return f, nil
}

// stringList reads an array whose items are strings, each with a pattern or
// an enum.
func stringList(f field, items map[string]json.RawMessage) (field, error) {
	var kind string
	_ = json.Unmarshal(items["type"], &kind)
	for key := range items {
		if key != "type" && key != "pattern" && key != "enum" {
			return f, fmt.Errorf("has items using %q; a list holds contracts ($ref) or strings with a pattern or enum", key)
		}
	}
	if kind != "string" {
		return f, fmt.Errorf("is an array whose items are neither a single $ref nor strings")
	}
	_ = json.Unmarshal(items["pattern"], &f.pattern)
	_ = json.Unmarshal(items["enum"], &f.enum)
	if f.pattern == "" && f.enum == nil {
		return f, fmt.Errorf("is a list of strings without pattern or enum. Say what a valid item looks like")
	}
	if f.pattern != "" {
		if _, err := regexp.Compile(f.pattern); err != nil {
			return f, fmt.Errorf("has an item pattern Go cannot compile: %v", err)
		}
	}
	f.kind = "strings"
	return f, nil
}

// orderedObject decodes a JSON object, keeping its keys in the order written.
func orderedObject(raw json.RawMessage) ([]string, map[string]json.RawMessage, error) {
	values := map[string]json.RawMessage{}
	if raw == nil {
		return nil, values, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, nil, fmt.Errorf("not a JSON object")
	}
	var names []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		name := tok.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, nil, err
		}
		names = append(names, name)
		values[name] = value
	}
	return names, values, nil
}

// ordered puts every schema after the schemas it refers to, alphabetically
// otherwise, so the output is the same on every run.
func ordered(all []*schema) []*schema {
	byTitle := map[string]*schema{}
	for _, s := range all {
		byTitle[s.title] = s
	}
	titles := make([]string, 0, len(all))
	for t := range byTitle {
		titles = append(titles, t)
	}
	sort.Strings(titles)
	var out []*schema
	done := map[string]bool{}
	var visit func(string)
	visit = func(title string) {
		if done[title] {
			return
		}
		done[title] = true
		for _, f := range byTitle[title].fields {
			if f.ref != "" {
				visit(f.ref)
			}
		}
		out = append(out, byTitle[title])
	}
	for _, t := range titles {
		visit(t)
	}
	return out
}

func set(keys ...string) map[string]bool {
	m := map[string]bool{}
	for _, k := range keys {
		m[k] = true
	}
	return m
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
