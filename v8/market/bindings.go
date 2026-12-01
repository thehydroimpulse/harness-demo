package market

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/google/jsonschema-go/jsonschema"
)

// Tool is one host tool as its binding sees it: its name on the host, its
// path under market, such as "portfolio.get_state", its description and the
// JSON schemas of its input and output.
type Tool struct {
	Name        string
	Path        string
	Description string
	Input       *jsonschema.Schema
	Output      *jsonschema.Schema
}

// Bindings are the typed functions programs and cells call tools through,
// generated as TypeScript from each tool's schemas.
type Bindings struct {
	tools []Tool
}

// NewBindings sorts tools by path. A path that is not dotted lower case
// names, the path search, two tools on one path, or a path that is both a
// function and a group return an error.
func NewBindings(tools []Tool) (Bindings, error) {
	tools = slices.Clone(tools)
	slices.SortFunc(tools, func(a, b Tool) int { return cmp.Compare(a.Path, b.Path) })
	for i, t := range tools {
		if t.Path == "search" || strings.HasPrefix(t.Path, "search.") {
			return Bindings{}, fmt.Errorf("tool %s: market.search is taken", t.Name)
		}
		if !pathPattern.MatchString(t.Path) {
			return Bindings{}, fmt.Errorf("tool %s: path %q is not dotted lower case names", t.Name, t.Path)
		}
		if i > 0 && (tools[i-1].Path == t.Path || strings.HasPrefix(t.Path, tools[i-1].Path+".")) {
			return Bindings{}, fmt.Errorf("tools %s and %s share the path %s", tools[i-1].Name, t.Name, tools[i-1].Path)
		}
	}
	return Bindings{tools: tools}, nil
}

var pathPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)

const (
	header = "// Code generated from glud's tools by harness/v8/market. DO NOT EDIT.\n// go test ./market -update writes it again.\n"
	intro  = "// market calls the host's tools. Each call returns the tool's output. A tool\n// that fails throws an error with failed set.\n"
)

// Module is the @harness/market module: the market object, whose functions
// call the host's tools, the types of their inputs and outputs, and
// market.search, which returns the declarations of the tools that match.
func (b Bindings) Module() string {
	var s strings.Builder
	s.WriteString(header + "\nimport { program } from \"@harness/sdk\";\n\n" + intro + "export interface Market ")
	b.writeTree(&s, ";", searchSignature, Tool.writeSignature)
	s.WriteString("\n\nexport const market: Market = ")
	b.writeTree(&s, ",", "  search: (words) => search(DECLARATIONS, words),\n", Tool.writeCall)
	s.WriteString(";\n\n// DECLARATIONS holds each tool's declaration by path, as market.search\n// returns it.\nconst DECLARATIONS: Record<string, string> = {\n")
	for _, t := range b.tools {
		fmt.Fprintf(&s, "  %q: %s,\n", t.Path, quoteTemplate(t.Declaration()))
	}
	s.WriteString("};\n\n" + searchSource)
	b.writeTypes(&s, "export ")
	return s.String()
}

// Index lists the functions on market, one line each with the first
// sentence of its tool's description, for the model's prompt. The full
// declarations stay out of the prompt: a cell reads the ones it needs with
// market.search.
func (b Bindings) Index() string {
	var s strings.Builder
	s.WriteString("market.search(words) returns the TypeScript declarations of the tools that match words, such as \"risk.measure\" or \"fund trend\": each one's input and output types. Read a tool's declaration before the first call to it.\n")
	for _, t := range b.tools {
		fmt.Fprintf(&s, "- market.%s: %s\n", t.Path, t.Summary())
	}
	return s.String()
}

// Declaration is t's function and the types of its input and output, as
// TypeScript a cell reads.
func (t Tool) Declaration() string {
	var s strings.Builder
	writeComment(&s, t.Description, "")
	fmt.Fprintf(&s, "market.%s(%s): %s;\n", t.Path, t.Parameter(), t.TypeName("Output"))
	b := Bindings{tools: []Tool{t}}
	b.writeTypes(&s, "")
	return s.String()
}

// Summary is the first clause of t's description, up to its first full
// stop or colon, cut at a word to at most 90 characters.
func (t Tool) Summary() string {
	text := strings.Join(strings.Fields(t.Description), " ")
	for _, end := range []string{". ", ": "} {
		if i := strings.Index(text, end); i >= 0 {
			text = text[:i]
		}
	}
	text = strings.TrimSuffix(text, ".")
	if len(text) <= 90 {
		return text
	}
	cut := strings.LastIndex(text[:90], " ")
	return strings.TrimRight(text[:cut], ",:;") + "…"
}

// quoteTemplate is text as a TypeScript template literal.
func quoteTemplate(text string) string {
	r := strings.NewReplacer("\\", "\\\\", "`", "\\`", "${", "\\${")
	return "`" + r.Replace(text) + "`"
}

const searchSignature = "  /** The TypeScript declarations of the tools that match words, best match first: a path such as \"risk.measure\", or words from what a tool does. */\n  search(words: string): string;\n"

// searchSource ranks the tools for market.search: a word that names part of
// a tool's path counts three, a word in its declaration one. It returns the
// best match and those that score at least half as well, at most three.
const searchSource = `function search(declarations: Record<string, string>, words: string): string {
  const terms = words.toLowerCase().split(/[^a-z0-9]+/).filter((w) => w.length > 1);
  const ranked = Object.entries(declarations)
    .map(([path, text]) => {
      const names = path.toLowerCase().split(/[._]/);
      const body = text.toLowerCase();
      const score = terms.reduce((sum, w) => sum + (names.includes(w) ? 3 : body.includes(w) ? 1 : 0), 0);
      return { path, text, score };
    })
    .filter((t) => t.score > 0)
    .sort((a, b) => b.score - a.score || (a.path < b.path ? -1 : 1));
  if (ranked.length === 0) {
    return "No tool matches " + JSON.stringify(words) + ". The tools: " + Object.keys(declarations).join(", ");
  }
  const best = ranked[0].score;
  return ranked
    .filter((t) => t.score * 2 >= best)
    .slice(0, 3)
    .map((t) => t.text)
    .join("\n");
}
`

// writeTree writes the tools as nested objects by path, top first, each
// tool written by leaf and each group ended with end.
func (b Bindings) writeTree(s *strings.Builder, end, top string, leaf func(t Tool, s *strings.Builder, name, indent string)) {
	var walk func(prefix []string, indent string)
	walk = func(prefix []string, indent string) {
		s.WriteString("{\n")
		if len(prefix) == 0 {
			s.WriteString(top)
		}
		var groups []string
		for _, t := range b.tools {
			parts := strings.Split(t.Path, ".")
			if len(parts) <= len(prefix) || !slices.Equal(parts[:len(prefix)], prefix) {
				continue
			}
			name := parts[len(prefix)]
			if len(parts) == len(prefix)+1 {
				leaf(t, s, name, indent+"  ")
				continue
			}
			if slices.Contains(groups, name) {
				continue
			}
			groups = append(groups, name)
			fmt.Fprintf(s, "%s  %s: ", indent, name)
			walk(append(slices.Clone(prefix), name), indent+"  ")
			s.WriteString(end + "\n")
		}
		s.WriteString(indent + "}")
	}
	walk(nil, "")
}

// writeTypes writes each tool's input and output types.
func (b Bindings) writeTypes(s *strings.Builder, export string) {
	for _, t := range b.tools {
		in, out := schema{t.Input}, schema{t.Output}
		if in.HasFields() {
			fmt.Fprintf(s, "\n%sinterface %s %s\n", export, t.TypeName("Input"), in.Type(""))
		}
		if out.HasFields() && out.Schema.Type == "object" {
			fmt.Fprintf(s, "\n%sinterface %s %s\n", export, t.TypeName("Output"), out.Type(""))
			continue
		}
		fmt.Fprintf(s, "\n%stype %s = %s;\n", export, t.TypeName("Output"), out.Type(""))
	}
}

// writeSignature writes t's function as an interface member.
func (t Tool) writeSignature(s *strings.Builder, name, indent string) {
	writeComment(s, t.Description, indent)
	fmt.Fprintf(s, "%s%s(%s): %s;\n", indent, name, t.Parameter(), t.TypeName("Output"))
}

// writeCall writes t's function as an object member that calls the host.
func (t Tool) writeCall(s *strings.Builder, name, indent string) {
	if t.Parameter() == "" {
		fmt.Fprintf(s, "%s%s: () => program.tool(%q),\n", indent, name, t.Name)
		return
	}
	fmt.Fprintf(s, "%s%s: (input) => program.tool(%q, input),\n", indent, name, t.Name)
}

// Parameter is t's parameter list: none when its input has no fields, and
// optional when none of its fields are required.
func (t Tool) Parameter() string {
	switch {
	case !(schema{t.Input}).HasFields():
		return ""
	case len(t.Input.Required) == 0:
		return "input?: " + t.TypeName("Input")
	}
	return "input: " + t.TypeName("Input")
}

// TypeName is t's path in Pascal case with suffix, such as
// PortfolioGetStateInput.
func (t Tool) TypeName(suffix string) string {
	var s strings.Builder
	for word := range strings.FieldsFuncSeq(t.Path, func(r rune) bool { return r == '.' || r == '_' }) {
		r := []rune(word)
		r[0] = unicode.ToUpper(r[0])
		s.WriteString(string(r))
	}
	return s.String() + suffix
}

// schema is a JSON schema written as a TypeScript type.
type schema struct {
	*jsonschema.Schema
}

// HasFields reports whether s is an object with named fields.
func (s schema) HasFields() bool { return s.Schema != nil && len(s.Properties) > 0 }

// Type is the TypeScript type of s, indented as at indent: a union of each
// JSON type it allows, with null last.
func (s schema) Type(indent string) string {
	if s.Schema == nil {
		return "unknown"
	}
	types := s.Types
	if s.Schema.Type != "" {
		types = []string{s.Schema.Type}
	}
	var union []string
	for _, t := range types {
		if t != "null" {
			union = append(union, s.single(t, indent))
		}
	}
	if slices.Contains(types, "null") {
		union = append(union, "null")
	}
	if len(union) == 0 {
		return "unknown"
	}
	return strings.Join(union, " | ")
}

// single is the TypeScript type of s as the one JSON type t.
func (s schema) single(t, indent string) string {
	switch t {
	case "string":
		if len(s.Enum) == 0 {
			return "string"
		}
		var values []string
		for _, v := range s.Enum {
			values = append(values, fmt.Sprintf("%q", v))
		}
		return strings.Join(values, " | ")
	case "integer", "number":
		return "number"
	case "boolean":
		return "boolean"
	case "array":
		item := schema{s.Items}.Type(indent)
		if strings.Contains(item, " ") && !strings.HasPrefix(item, "{") {
			return "(" + item + ")[]"
		}
		return item + "[]"
	case "object":
		return s.object(indent)
	}
	return "unknown"
}

// object is s as a type literal: its fields in order, a map as a Record,
// and an object that allows nothing as {}.
func (s schema) object(indent string) string {
	if !s.HasFields() {
		switch extra := s.AdditionalProperties; {
		case extra == nil:
			return "Record<string, unknown>"
		case extra.Not != nil:
			return "{}"
		default:
			return "Record<string, " + schema{extra}.Type(indent) + ">"
		}
	}
	var b strings.Builder
	b.WriteString("{\n")
	for _, name := range s.fieldOrder() {
		field := s.Properties[name]
		writeComment(&b, field.Description, indent+"  ")
		optional := "?"
		if slices.Contains(s.Required, name) {
			optional = ""
		}
		fmt.Fprintf(&b, "%s  %s%s: %s;\n", indent, key(name), optional, schema{field}.Type(indent+"  "))
	}
	b.WriteString(indent + "}")
	return b.String()
}

// fieldOrder is the order of s's fields: as the Go struct declares them,
// then any others by name.
func (s schema) fieldOrder() []string {
	names := slices.Clone(s.PropertyOrder)
	var rest []string
	for name := range s.Properties {
		if !slices.Contains(names, name) {
			rest = append(rest, name)
		}
	}
	slices.Sort(rest)
	return append(names, rest...)
}

var identifier = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)

// key is a field name as a TypeScript key, quoted when it is not an
// identifier.
func key(name string) string {
	if identifier.MatchString(name) {
		return name
	}
	return fmt.Sprintf("%q", name)
}

// writeComment writes text on one line as a doc comment, when there is any.
func writeComment(b *strings.Builder, text, indent string) {
	text = strings.Join(strings.Fields(strings.ReplaceAll(text, "*/", "* /")), " ")
	if text == "" {
		return
	}
	fmt.Fprintf(b, "%s/** %s */\n", indent, text)
}
