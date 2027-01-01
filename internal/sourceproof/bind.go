package sourceproof

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf16"
)

// Edit is the producer's named textual fault injection. Its edits apply in
// order to exactly one source or module. They are never silently skipped.
type Edit struct {
	Name  string
	In    string
	Edits [][2]string
}

// BoundUnit describes the original bytes and the exact producer wrapper
// that must be compiled into the actual JS realm. Prefix counts JS UTF-16
// source offsets, as the producer's coverage receipt does.
type BoundUnit struct {
	Name   string
	Kind   string
	Line   int
	Digest string
	Code   string
	Prefix int
	Script string
}

const (
	scopeReturn = "(function (scope) { with (scope) { return ("
	scopeStmt   = "(function (scope) { with (scope) { "
	scopeAsync  = "(function (scope) { with (scope) { return (async () => { "
)

// The producer's JS regular expressions define the source cut. JS \w is
// ASCII and its whitespace includes the following Unicode code points.
const jsSpace = `[\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`
const jsDot = `[^\r\n\x{2028}\x{2029}]`

var (
	declaration = regexp.MustCompile(`^(?:(?:async )?function ([\w$]+)\(|(?:const|let|var|class) ([\w$]+))`)
	mutableDecl = regexp.MustCompile(`^(let|var|class) `)
	constPrefix = regexp.MustCompile(`^const [\w$]+ = `)
	constSuffix = regexp.MustCompile(`;` + jsSpace + `*(//` + jsDot + `*)?$`)
	funcSuffix  = regexp.MustCompile(`^\}` + jsSpace + `*(//` + jsDot + `*)?$`)
)

// Bindings is an exact textual index of the source under proof, after the
// optional named mutant. It makes no semantic finding on its own: actual
// JS compilation/execution must accept or refuse each returned wrapper.
type Bindings struct {
	file    string
	lines   []string
	index   map[string][]int
	modules map[string]string
}

func ApplyEdit(text string, edit Edit) (string, error) {
	for _, change := range edit.Edits {
		from, to := change[0], change[1]
		if from == "" {
			// JS split("") counts UTF-16 code units. No UTF-8 string can
			// represent a split surrogate pair without changing JS bytes.
			// Refuse that unsupported case, never invent a matching edit.
			units := utf16.Encode([]rune(text))
			if len(units) != 2 {
				return "", fmt.Errorf("edit %s: empty text splits into %d code units, not two", edit.Name, len(units))
			}
			runes := []rune(text)
			if len(runes) != 2 {
				return "", fmt.Errorf("edit %s: cannot split a surrogate pair in UTF-8 source", edit.Name)
			}
			text = string(runes[0]) + to + string(runes[1])
			continue
		}
		parts := strings.Split(text, from)
		if len(parts) != 2 {
			return "", fmt.Errorf("edit %s: %q occurs %d times, not once", edit.Name, from, len(parts)-1)
		}
		text = strings.Join(parts, to)
	}
	return text, nil
}

func NewBindings(source Source, modules map[string]Source, edit *Edit) (*Bindings, error) {
	b := &Bindings{file: source.File, index: map[string][]int{}, modules: map[string]string{}}
	if edit != nil && edit.In != "" {
		if _, ok := modules[edit.In]; !ok {
			return nil, fmt.Errorf("edit %s: there is no module %s", edit.Name, edit.In)
		}
	}
	for name, module := range modules {
		text := module.Text
		if edit != nil && edit.In == name {
			var err error
			text, err = ApplyEdit(text, *edit)
			if err != nil {
				return nil, err
			}
		}
		b.modules[name] = text
	}
	text := source.Text
	if edit != nil && edit.In == "" {
		var err error
		text, err = ApplyEdit(text, *edit)
		if err != nil {
			return nil, err
		}
	}
	b.lines = strings.Split(text, "\n")
	for i, line := range b.lines {
		match := declaration.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		name := match[1]
		if name == "" {
			name = match[2]
		}
		b.index[name] = append(b.index[name], i)
	}
	return b, nil
}

func unit(name, kind string, line int, digestText, code, prefix, suffix string) BoundUnit {
	return BoundUnit{
		Name: name, Kind: kind, Line: line, Digest: SHA256([]byte(digestText)),
		Code: code, Prefix: len(utf16.Encode([]rune(prefix))), Script: prefix + code + suffix,
	}
}

func closesBracket(line string) bool {
	return line != "" && strings.ContainsRune("}])", rune(line[0]))
}

func (b *Bindings) Bind(name string) (BoundUnit, error) {
	starts := b.index[name]
	if len(starts) != 1 {
		return BoundUnit{}, fmt.Errorf("%s is declared %d times at the top level of %s, and is no stated boundary", name, len(starts), b.file)
	}
	start := starts[0]
	first := b.lines[start]
	if mutableDecl.MatchString(first) {
		return BoundUnit{}, fmt.Errorf("%s is mutable or a class; state it as a boundary", name)
	}
	isConst := strings.HasPrefix(first, "const ")
	end := start
	closed := strings.HasSuffix(first, "}")
	if isConst {
		closed = constSuffix.MatchString(first)
	}
	if !closed {
		for end++; end < len(b.lines); end++ {
			if (isConst && closesBracket(b.lines[end])) || (!isConst && funcSuffix.MatchString(b.lines[end])) {
				break
			}
		}
	}
	body := strings.Join(b.lines[start:min(end+1, len(b.lines))], "\n")
	code, kind := body, "function"
	if isConst {
		kind = "const"
		code = constSuffix.ReplaceAllString(constPrefix.ReplaceAllString(body, ""), "")
	}
	return unit(name, kind, start+1, body, code, scopeReturn, "\n); } })"), nil
}

func (b *Bindings) Statement(first string) (BoundUnit, error) {
	var starts []int
	for i, line := range b.lines {
		if line == first {
			starts = append(starts, i)
		}
	}
	if len(starts) != 1 {
		return BoundUnit{}, fmt.Errorf("the source has the line %q %d times, not once", first, len(starts))
	}
	start := starts[0]
	depth := first[:len(first)-len(strings.TrimLeft(first, " "))]
	end := start + 1
	for ; end < len(b.lines); end++ {
		line := b.lines[end]
		if strings.HasPrefix(line, depth) && closesBracket(line[len(depth):]) {
			break
		}
	}
	code := strings.Join(b.lines[start:min(end+1, len(b.lines))], "\n")
	return unit(first, "statement", start+1, code, code, scopeStmt, "\n} })"), nil
}

func (b *Bindings) Excerpt(lines string) (BoundUnit, error) {
	all := "\n" + strings.Join(b.lines, "\n") + "\n"
	parts := strings.Split(all, "\n"+lines+"\n")
	if len(parts) != 2 {
		return BoundUnit{}, fmt.Errorf("the source has these lines %d times, not once: %s", len(parts)-1, strings.Split(strings.TrimSpace(lines), "\n")[0])
	}
	return unit(lines, "excerpt", strings.Count(parts[0], "\n")+1, lines, lines, scopeAsync, "\n})(); } })"), nil
}

func (b *Bindings) Module(name string) (BoundUnit, error) {
	text, ok := b.modules[name]
	if !ok {
		return BoundUnit{}, fmt.Errorf("no stated module %s", name)
	}
	return unit(name, "module", 1, text, text, scopeStmt, "\n} })"), nil
}

// CheckDeclaration uses the actual JS runtime's JSON.stringify(value)
// result to avoid changing its number/string/undefined semantics.
func (b *Bindings) CheckDeclaration(name, serializedValue string) error {
	declared := "let " + name + " = " + serializedValue + ";"
	count := 0
	for _, line := range b.lines {
		if line == declared {
			count++
		}
	}
	if count != 1 {
		return fmt.Errorf("the source does not declare: %s", declared)
	}
	return nil
}

func (b *Bindings) InitialValue(name string) (string, error) {
	// The original producer interpolates the name into its regex as is.
	pattern, err := regexp.Compile(`^let ` + name + ` = (` + jsDot + `+);$`)
	if err != nil {
		return "", err
	}
	var found []string
	for _, i := range b.index[name] {
		if match := pattern.FindStringSubmatch(b.lines[i]); match != nil {
			found = append(found, match[1])
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf("the source declares let %s with a value %d times, not once", name, len(found))
	}
	return scopeReturn + found[0] + "); } })", nil
}
