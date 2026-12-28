package bundle

import (
	"path"
	"regexp"
	"strings"
)

// ignoreRule is one line of a .gitignore file.
type ignoreRule struct {
	base    string // The folder with the file; its patterns apply below it.
	pattern *regexp.Regexp
	negated bool
	folders bool // Matches only folders.
}

type ignoreRules []ignoreRule

// ignored reports whether a path is excluded. As in Git, the last rule that
// matches decides. Rules of a folder must follow those of its parents.
func (rules ignoreRules) ignored(name string, folder bool) bool {
	for i := len(rules) - 1; i >= 0; i-- {
		r := rules[i]
		rel := name
		if r.base != "." {
			var below bool
			if rel, below = strings.CutPrefix(name, r.base+"/"); !below {
				continue
			}
		}
		if (folder || !r.folders) && r.pattern.MatchString(rel) {
			return !r.negated
		}
	}
	return false
}

// parseIgnore reads the .gitignore file of the folder base. Lines that Git
// couldn't use either are skipped.
func parseIgnore(base, content string) ignoreRules {
	var rules ignoreRules
	for line := range strings.Lines(content) {
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		for strings.HasSuffix(line, " ") && !strings.HasSuffix(line, `\ `) {
			line = line[:len(line)-1]
		}
		if line == "" || line[0] == '#' {
			continue
		}
		r := ignoreRule{base: path.Clean(base)}
		line, r.negated = strings.CutPrefix(line, "!")
		line, r.folders = strings.CutSuffix(line, "/")
		// A pattern with a slash starts at its folder. Others match a name at
		// any depth.
		if anchored := strings.Contains(line, "/"); !anchored {
			line = "**/" + line
		}
		pattern, err := regexp.Compile(globPattern(strings.TrimPrefix(line, "/")))
		if err != nil {
			continue
		}
		r.pattern = pattern
		rules = append(rules, r)
	}
	return rules
}

// globPattern translates a .gitignore pattern to a regular expression.
func globPattern(glob string) string {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(glob); {
		rest := glob[i:]
		start := i == 0 || glob[i-1] == '/'
		switch {
		case start && strings.HasPrefix(rest, "**/"):
			b.WriteString("(?:.*/)?")
			i += 3
		case start && rest == "**":
			b.WriteString(".+")
			i += 2
		case rest[0] == '*':
			b.WriteString("[^/]*")
			i++
		case rest[0] == '?':
			b.WriteString("[^/]")
			i++
		case rest[0] == '[':
			end := classEnd(rest)
			if end < 0 {
				return "[" // Doesn't compile: an unclosed class matches nothing.
			}
			class := rest[1:end]
			b.WriteString("[")
			if class[0] == '!' || class[0] == '^' {
				b.WriteString("^/")
				class = class[1:]
			}
			b.WriteString(strings.ReplaceAll(class, "[", `\[`))
			b.WriteString("]")
			i += end + 1
		case rest[0] == '\\' && len(rest) > 1:
			b.WriteString(regexp.QuoteMeta(rest[1:2]))
			i += 2
		default:
			b.WriteString(regexp.QuoteMeta(rest[:1]))
			i++
		}
	}
	b.WriteString("$")
	return b.String()
}

// classEnd finds the bracket that closes the class at the start of s. A
// bracket right after the start belongs to the class.
func classEnd(s string) int {
	i := 1
	if i < len(s) && (s[i] == '!' || s[i] == '^') {
		i++
	}
	if i < len(s) && s[i] == ']' {
		i++
	}
	for ; i < len(s); i++ {
		if s[i] == '\\' {
			i++
		} else if s[i] == ']' {
			return i
		}
	}
	return -1
}
