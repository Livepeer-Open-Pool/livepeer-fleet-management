package contractgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

func renderZod(all []*schema) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "// %s\nimport { z } from \"zod\";\n", header)
	for _, s := range all {
		fmt.Fprintf(&b, "\n/** %s */\nexport const %s = z.object({\n", s.description, s.title)
		for _, f := range s.fields {
			if f.description != "" {
				fmt.Fprintf(&b, "  /** %s */\n", f.description)
			}
			fmt.Fprintf(&b, "  %s: %s,\n", f.name, zodType(f))
		}
		fmt.Fprintf(&b, "});\nexport type %[1]s = z.infer<typeof %[1]s>;\n", s.title)
	}
	return []byte(b.String())
}

func zodType(f field) string {
	switch {
	case f.kind == "ref":
		return f.ref
	case f.kind == "array":
		return "z.array(" + f.ref + ")"
	case f.kind == "strings" && f.enum != nil:
		return "z.array(" + zodType(field{kind: "string", enum: f.enum}) + ")"
	case f.kind == "strings":
		return "z.array(" + zodType(field{kind: "string", pattern: f.pattern}) + ")"
	case f.kind == "boolean":
		return "z.boolean()"
	case f.kind == "integer":
		out := "z.int()"
		if f.min != nil {
			out += fmt.Sprintf(".min(%d)", *f.min)
		}
		if f.max != nil {
			out += fmt.Sprintf(".max(%d)", *f.max)
		}
		return out
	case f.enum != nil:
		quoted := make([]string, len(f.enum))
		for i, e := range f.enum {
			quoted[i] = jsString(e)
		}
		return "z.enum([" + strings.Join(quoted, ", ") + "])"
	case f.format == "date-time":
		return "z.iso.datetime({ offset: true })"
	}
	return "z.string().regex(new RegExp(" + jsString(f.pattern) + "))"
}

// jsString writes s as a JavaScript string literal.
func jsString(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(buf.String(), "\n")
}
