package sourceproof

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

var methodSubject = regexp.MustCompile(`^\w+\.\w+$`)
var uncoveredWord = regexp.MustCompile(`\w`)

// projectCoverage is an evidence projection, not a substitute for the
// producer differential. It uses only actual native compiler spans and
// execution hits, declines unknown/non-nested ranges, and reproduces the
// producer's line reporting convention including JS UTF-16 offsets.
func projectCoverage(c *nativeCoverage, ranges []NativeCoverageRange, units map[string]BoundUnit, subjects []string) ([]string, error) {
	var result []string
	for _, subject := range subjects {
		unitName, method := subject, ""
		if methodSubject.MatchString(subject) {
			unitName, method, _ = strings.Cut(subject, ".")
		}
		unit, ok := units[unitName]
		if !ok {
			result = append(result, subject+": never ran")
			continue
		}
		scriptName := "bound:" + unitName
		text, ok := c.text[scriptName]
		if !ok || text != unit.Script {
			return nil, fmt.Errorf("coverage source text does not equal bound wrapper %q", unitName)
		}
		selected := map[int][]NativeCoverageRange{}
		for _, r := range ranges {
			if r.File == scriptName {
				selected[r.ScriptID] = append(selected[r.ScriptID], r)
			}
		}
		if len(selected) == 0 {
			return nil, fmt.Errorf("no native range catalog for bound %q", unitName)
		}
		mask := make([]bool, unit.Prefix+utf16len(unit.Code))
		// Producer projects each actual compiled script separately, then ORs
		// its hit mask by bound name. Never combine counters before projection.
		for _, script := range selected {
			one, err := producerCoverageMask(text, len(mask), script)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", unitName, err)
			}
			for i, hit := range one {
				mask[i] = mask[i] || hit
			}
		}
		lines := strings.Split(unit.Code, "\n")
		first, last := 0, len(lines)-1
		if method != "" {
			pattern, err := regexp.Compile(`^    (?:async )?` + method + `\(.*\{`)
			if err != nil {
				return nil, err
			}
			first = -1
			for i, line := range lines {
				if pattern.MatchString(line) {
					first = i
					break
				}
			}
			if first < 0 {
				return nil, fmt.Errorf("%s is not in the source", subject)
			}
			last = first
			if !strings.HasSuffix(lines[first], "}") {
				last = -1
				for i := first + 1; i < len(lines); i++ {
					if lines[i] == "    }" {
						last = i
						break
					}
				}
			}
			if last < 0 {
				return nil, fmt.Errorf("%s is not in the source", subject)
			}
		}
		at := unit.Prefix
		for i, line := range lines {
			if i >= first && i <= last {
				// Producer spreads the line into code points before using
				// their index against a UTF-16 coverage vector; reproduce
				// that existing reporting convention, not a new mapping.
				var missed []rune
				for column, r := range []rune(line) {
					if at+column >= len(mask) || !mask[at+column] {
						missed = append(missed, r)
					}
				}
				fragment := strings.TrimSpace(string(missed))
				if uncoveredWord.MatchString(fragment) {
					prefix := ""
					if unitName != subject {
						prefix = unitName + " "
					}
					result = append(result, fmt.Sprintf("%s%d: %s", prefix, unit.Line+i, fragment))
				}
			}
			at += utf16len(line) + 1
		}
	}
	if result == nil {
		result = []string{}
	}
	return result, nil
}

func utf16len(text string) int { return len(utf16.Encode([]rune(text))) }
func utf16offset(text string, offset int) (int, error) {
	if offset < 0 || offset > len(text) || (offset < len(text) && !utf8.RuneStart(text[offset])) {
		return 0, fmt.Errorf("invalid exact UTF-8 span offset %d", offset)
	}
	return utf16len(text[:offset]), nil
}

func coverageMask(text string, size int, ranges []NativeCoverageRange) ([]bool, error) {
	sort.SliceStable(ranges, func(i, j int) bool {
		a, b := ranges[i], ranges[j]
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		if a.End != b.End {
			return a.End > b.End
		}
		// Equivalent spans are allowed only with the same binary evidence.
		return a.Kind < b.Kind
	})
	mask := make([]bool, size)
	type interval struct {
		start, end int
		hit        bool
	}
	var stack []interval
	for _, r := range ranges {
		if r.End <= r.Start {
			return nil, fmt.Errorf("unavailable exact coverage range")
		}
		start, err := utf16offset(text, r.Start)
		if err != nil {
			return nil, err
		}
		end, err := utf16offset(text, r.End)
		if err != nil {
			return nil, err
		}
		hit := r.Count != 0
		for len(stack) > 0 && start >= stack[len(stack)-1].end {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			parent := stack[len(stack)-1]
			if end > parent.end {
				return nil, fmt.Errorf("non-nested native coverage intervals")
			}
			if start == parent.start && end == parent.end && hit != parent.hit {
				return nil, fmt.Errorf("conflicting equal native coverage spans")
			}
		}
		stack = append(stack, interval{start, end, hit})
		for at := max(start, 0); at < min(end, size); at++ {
			mask[at] = hit
		}
	}
	return mask, nil
}
