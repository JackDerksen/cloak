package tools

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// tomlDoc edits a TOML file line by line, so everything cloak does not
// touch (comments, alignment, ordering) stays exactly as it was. It knows
// enough TOML to find tables, keys and the full extent of each value,
// including multi-line arrays and strings. Callers re-parse the result
// with a real TOML parser before anything is written (see validTOML).
type tomlDoc struct {
	lines   []string
	newline bool // whether the text ended with a newline
}

type tomlEntry struct {
	key                 string
	line                int // where the key starts
	valueLine, valueCol int
	endLine, endCol     int // exclusive end of the value
}

type tomlSection struct {
	name    string
	header  int // -1 for the root table
	end     int // first line after the section
	entries []tomlEntry
}

func parseTOMLDoc(text string) *tomlDoc {
	d := &tomlDoc{newline: text == "" || strings.HasSuffix(text, "\n")}
	text = strings.TrimSuffix(text, "\n")
	if text != "" {
		d.lines = strings.Split(text, "\n")
	}
	return d
}

func (d *tomlDoc) String() string {
	s := strings.Join(d.lines, "\n")
	if d.newline && len(d.lines) > 0 {
		s += "\n"
	}
	return s
}

func (d *tomlDoc) scan() ([]tomlSection, error) {
	sections := []tomlSection{{header: -1}}
	for i := 0; i < len(d.lines); i++ {
		line := d.lines[i]
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "" || strings.HasPrefix(trimmed, "#"):
			continue
		case strings.HasPrefix(trimmed, "["):
			sections[len(sections)-1].end = i
			inner := strings.TrimLeft(trimmed, "[")
			close := strings.Index(inner, "]")
			if close < 0 {
				return nil, fmt.Errorf("line %d: unterminated table header", i+1)
			}
			sections = append(sections, tomlSection{name: normalizeKey(inner[:close]), header: i})
		default:
			eq := indexOutsideQuotes(line, '=')
			if eq < 0 {
				return nil, fmt.Errorf("line %d: expected key = value", i+1)
			}
			col := eq + 1
			for col < len(line) && (line[col] == ' ' || line[col] == '\t') {
				col++
			}
			endLine, endCol, err := scanValue(d.lines, i, col)
			if err != nil {
				return nil, err
			}
			s := &sections[len(sections)-1]
			s.entries = append(s.entries, tomlEntry{
				key: normalizeKey(line[:eq]), line: i,
				valueLine: i, valueCol: col, endLine: endLine, endCol: endCol,
			})
			i = endLine
		}
	}
	sections[len(sections)-1].end = len(d.lines)
	return sections, nil
}

// scanValue finds where the value starting at lines[line][col] ends.
func scanValue(lines []string, line, col int) (int, int, error) {
	depth := 0
	for l := line; l < len(lines); l, col = l+1, 0 {
		s := lines[l]
		for c := col; c < len(s); {
			switch {
			case strings.HasPrefix(s[c:], `"""`) || strings.HasPrefix(s[c:], "'''"):
				delim := s[c : c+3]
				el, ec, ok := findClose(lines, l, c+3, delim)
				if !ok {
					return 0, 0, fmt.Errorf("line %d: unterminated multi-line string", l+1)
				}
				if depth == 0 {
					return el, ec, nil
				}
				l, s, c = el, lines[el], ec
			case s[c] == '"' || s[c] == '\'':
				end := closeQuote(s, c)
				if end < 0 {
					return 0, 0, fmt.Errorf("line %d: unterminated string", l+1)
				}
				if depth == 0 {
					return l, end, nil
				}
				c = end
			case s[c] == '[' || s[c] == '{':
				depth++
				c++
			case s[c] == ']' || s[c] == '}':
				depth--
				c++
				if depth == 0 {
					return l, c, nil
				}
			case s[c] == '#':
				if depth == 0 {
					return 0, 0, fmt.Errorf("line %d: missing value", l+1)
				}
				c = len(s)
			case depth == 0:
				// A bare value: a number, boolean, date or hex integer.
				end := c
				for end < len(s) && s[end] != ' ' && s[end] != '\t' && s[end] != '#' {
					end++
				}
				return l, end, nil
			default:
				c++
			}
		}
		if depth == 0 {
			return 0, 0, fmt.Errorf("line %d: missing value", line+1)
		}
	}
	return 0, 0, fmt.Errorf("line %d: unterminated value", line+1)
}

// closeQuote returns the index just past the quote closing the string that
// opens at s[start].
func closeQuote(s string, start int) int {
	q := s[start]
	for i := start + 1; i < len(s); i++ {
		if q == '"' && s[i] == '\\' {
			i++
			continue
		}
		if s[i] == q {
			return i + 1
		}
	}
	return -1
}

func findClose(lines []string, l, c int, delim string) (int, int, bool) {
	for ; l < len(lines); l, c = l+1, 0 {
		if i := strings.Index(lines[l][c:], delim); i >= 0 {
			end := c + i + 3
			// Up to two extra quotes may belong to the string.
			for end < len(lines[l]) && lines[l][end] == delim[0] && end-(c+i) < 5 {
				end++
			}
			return l, end, true
		}
	}
	return 0, 0, false
}

func indexOutsideQuotes(s string, target byte) int {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"', '\'':
			end := closeQuote(s, i)
			if end < 0 {
				return -1
			}
			i = end - 1
		case target:
			return i
		}
	}
	return -1
}

// normalizeKey turns ` a . "b c" ` into `a.b c`.
func normalizeKey(raw string) string {
	var parts []string
	for _, p := range splitOutsideQuotes(raw, '.') {
		p = strings.TrimSpace(p)
		if len(p) >= 2 && (p[0] == '"' || p[0] == '\'') && p[len(p)-1] == p[0] {
			if p[0] == '"' {
				if u, err := strconv.Unquote(p); err == nil {
					p = u
				}
			} else {
				p = p[1 : len(p)-1]
			}
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, ".")
}

func splitOutsideQuotes(s string, sep byte) []string {
	var parts []string
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"', '\'':
			if end := closeQuote(s, i); end > 0 {
				i = end - 1
			}
		case sep:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func formatKey(key string) string {
	if bareKey.MatchString(key) {
		return key
	}
	return strconv.Quote(key)
}

func (d *tomlDoc) section(name string) (*tomlSection, error) {
	sections, err := d.scan()
	if err != nil {
		return nil, err
	}
	for i := range sections {
		if sections[i].name == name {
			return &sections[i], nil
		}
	}
	return nil, nil
}

// Set gives table.key the TOML value text, keeping the key's spacing and any
// trailing comment. A missing key or table is added.
func (d *tomlDoc) Set(table, key, value string) error {
	s, err := d.section(table)
	if err != nil {
		return err
	}
	if s == nil {
		if len(d.lines) > 0 {
			d.lines = append(d.lines, "")
		}
		d.lines = append(d.lines, "["+table+"]")
		d.lines = append(d.lines, strings.Split(formatKey(key)+" = "+value, "\n")...)
		return nil
	}
	for _, e := range s.entries {
		if e.key == key {
			replaced := d.lines[e.valueLine][:e.valueCol] + value + d.lines[e.endLine][e.endCol:]
			d.splice(e.valueLine, e.endLine+1, strings.Split(replaced, "\n"))
			return nil
		}
	}
	at := s.header + 1
	if len(s.entries) > 0 {
		at = s.entries[len(s.entries)-1].endLine + 1
	}
	d.splice(at, at, strings.Split(formatKey(key)+" = "+value, "\n"))
	return nil
}

// EnsureTable adds an empty [name] if the file lacks it but has a table
// beneath it, placing the header above the first such table (and the comment
// lines directly over it) rather than at the end of the file.
func (d *tomlDoc) EnsureTable(name string) error {
	sections, err := d.scan()
	if err != nil {
		return err
	}
	for _, s := range sections {
		if s.name == name {
			return nil
		}
	}
	for _, s := range sections {
		if s.header < 0 || !strings.HasPrefix(s.name, name+".") {
			continue
		}
		at := s.header
		for at > 0 && strings.HasPrefix(strings.TrimSpace(d.lines[at-1]), "#") {
			at--
		}
		d.splice(at, at, []string{"[" + name + "]", ""})
		return nil
	}
	return nil
}

// SetUncommenting is Set, except that a key the table lacks but has as a
// commented-out line ("# key = ...", as in a printed default config) takes
// that line's place instead of going after the table's last key.
func (d *tomlDoc) SetUncommenting(table, key, value string) error {
	s, err := d.section(table)
	if err != nil || s == nil {
		return d.Set(table, key, value)
	}
	for _, e := range s.entries {
		if e.key == key {
			return d.Set(table, key, value)
		}
	}
	inValue := func(i int) bool {
		for _, e := range s.entries {
			if i >= e.line && i <= e.endLine {
				return true
			}
		}
		return false
	}
	for i := s.header + 1; i < s.end; i++ {
		rest, ok := strings.CutPrefix(strings.TrimSpace(d.lines[i]), "#")
		if !ok || inValue(i) {
			continue
		}
		name, _, ok := strings.Cut(rest, "=")
		if ok && normalizeKey(strings.TrimSpace(name)) == key {
			d.splice(i, i+1, strings.Split(formatKey(key)+" = "+value, "\n"))
			return nil
		}
	}
	return d.Set(table, key, value)
}

// Remove deletes table.key, if present.
func (d *tomlDoc) Remove(table, key string) error {
	s, err := d.section(table)
	if err != nil || s == nil {
		return err
	}
	for _, e := range s.entries {
		if e.key == key {
			d.splice(e.line, e.endLine+1, nil)
			return nil
		}
	}
	return nil
}

// HasComment reports whether table.key has a comment after its value.
func (d *tomlDoc) HasComment(table, key string) bool {
	s, err := d.section(table)
	if err != nil || s == nil {
		return false
	}
	for _, e := range s.entries {
		if e.key == key {
			return strings.Contains(d.lines[e.endLine][e.endCol:], "#")
		}
	}
	return false
}

// EntriesText is the text of a table from its first key to the end of its
// last value: its keys and any comments between them.
func (d *tomlDoc) EntriesText(table string) (string, error) {
	s, err := d.section(table)
	if err != nil || s == nil || len(s.entries) == 0 {
		return "", err
	}
	first, last := s.entries[0].line, s.entries[len(s.entries)-1].endLine
	return strings.Join(d.lines[first:last+1], "\n"), nil
}

// RemoveTables deletes the table name and every table beneath it, along
// with the comment lines directly above each header that mention cloak.
func (d *tomlDoc) RemoveTables(name string) error {
	for {
		sections, err := d.scan()
		if err != nil {
			return err
		}
		found := false
		for _, s := range sections {
			if s.header < 0 || (s.name != name && !strings.HasPrefix(s.name, name+".")) {
				continue
			}
			start := s.header
			for start > 0 && strings.HasPrefix(strings.TrimSpace(d.lines[start-1]), "#") &&
				strings.Contains(d.lines[start-1], "cloak") {
				start--
			}
			d.splice(start, s.end, nil)
			found = true
			break
		}
		if !found {
			d.trimTrailingBlank()
			return nil
		}
	}
}

// Append adds a block at the end, after one blank line.
func (d *tomlDoc) Append(block string) {
	d.trimTrailingBlank()
	if len(d.lines) > 0 {
		d.lines = append(d.lines, "")
	}
	d.lines = append(d.lines, strings.Split(strings.TrimRight(block, "\n"), "\n")...)
	d.newline = true
}

func (d *tomlDoc) trimTrailingBlank() {
	for len(d.lines) > 0 && strings.TrimSpace(d.lines[len(d.lines)-1]) == "" {
		d.lines = d.lines[:len(d.lines)-1]
	}
}

func (d *tomlDoc) splice(from, to int, with []string) {
	d.lines = append(d.lines[:from], append(with, d.lines[to:]...)...)
}

// validTOML reports an error if text is not valid TOML.
func validTOML(text, path string) error {
	var v map[string]any
	if _, err := toml.Decode(text, &v); err != nil {
		return errors.New("cloak made invalid TOML for " + path + " (nothing was written): " + err.Error())
	}
	return nil
}
