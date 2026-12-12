package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Just enough JSON-with-comments handling to change one setting in place,
// leaving every other byte of the file alone.

type jsonTok struct {
	kind       byte // '"' string, 'a' atom, or the punctuation itself
	start, end int
}

func tokenizeJSONC(s string) ([]jsonTok, error) {
	var out []jsonTok
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case strings.HasPrefix(s[i:], "//"):
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return nil, errors.New("unterminated comment")
			}
			i += end + 4
		case c == '"':
			start := i
			for i++; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' {
					i++
				}
			}
			if i >= len(s) {
				return nil, errors.New("unterminated string")
			}
			i++
			out = append(out, jsonTok{'"', start, i})
		case strings.IndexByte("{}[]:,", c) >= 0:
			out = append(out, jsonTok{c, i, i + 1})
			i++
		default:
			start := i
			for i < len(s) && strings.IndexByte(" \t\n\r{}[]:,\"/", s[i]) < 0 {
				i++
			}
			out = append(out, jsonTok{'a', start, i})
		}
	}
	return out, nil
}

type jsonMember struct {
	key         string
	first, last int // token indices of the value
}

// jsonMembers lists the members of the object whose { is token open.
func jsonMembers(s string, toks []jsonTok, open int) ([]jsonMember, error) {
	var out []jsonMember
	for j := open + 1; ; {
		if j >= len(toks) {
			return nil, errors.New("unterminated object")
		}
		if toks[j].kind == '}' {
			return out, nil
		}
		if toks[j].kind != '"' || j+1 >= len(toks) || toks[j+1].kind != ':' {
			return nil, fmt.Errorf("expected a key at byte %d", toks[j].start)
		}
		var key string
		if err := json.Unmarshal([]byte(s[toks[j].start:toks[j].end]), &key); err != nil {
			return nil, err
		}
		last, err := skipJSONValue(toks, j+2)
		if err != nil {
			return nil, err
		}
		out = append(out, jsonMember{key, j + 2, last})
		j = last + 1
		if j < len(toks) && toks[j].kind == ',' {
			j++
		}
	}
}

func skipJSONValue(toks []jsonTok, first int) (int, error) {
	if first >= len(toks) {
		return 0, errors.New("missing value")
	}
	switch toks[first].kind {
	case '"', 'a':
		return first, nil
	case '{', '[':
		depth := 0
		for k := first; k < len(toks); k++ {
			switch toks[k].kind {
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					return k, nil
				}
			}
		}
		return 0, errors.New("unterminated value")
	}
	return 0, fmt.Errorf("unexpected %q at byte %d", toks[first].kind, toks[first].start)
}

type jsonEdit struct {
	start, end int
	with       string
}

func applyJSONEdits(s string, edits []jsonEdit) string {
	slices.SortFunc(edits, func(a, b jsonEdit) int { return b.start - a.start })
	for _, e := range edits {
		s = s[:e.start] + e.with + s[e.end:]
	}
	return s
}

// setJSONMember sets key in the top-level object to the JSON value text.
func setJSONMember(s, key, value string) (string, error) {
	toks, err := tokenizeJSONC(s)
	if err != nil {
		return "", err
	}
	if len(toks) == 0 || toks[0].kind != '{' {
		return "", errors.New("not a JSON object")
	}
	members, err := jsonMembers(s, toks, 0)
	if err != nil {
		return "", err
	}
	for _, m := range members {
		if m.key == key {
			return applyJSONEdits(s, []jsonEdit{{toks[m.first].start, toks[m.last].end, value}}), nil
		}
	}
	q, _ := json.Marshal(key)
	sep := ","
	if len(members) == 0 {
		sep = ""
	}
	at := toks[0].end
	return s[:at] + fmt.Sprintf("%s: %s%s", q, value, sep) + s[at:], nil
}

// setZedTheme points Zed at name for appearance ("dark" or "light"), and
// switches mode to that appearance when the setting has a mode.
func setZedTheme(s, name, appearance string) (string, error) {
	toks, err := tokenizeJSONC(s)
	if err != nil {
		return "", err
	}
	if len(toks) == 0 || toks[0].kind != '{' {
		return "", errors.New("settings.json is not an object")
	}
	q, _ := json.Marshal(name)
	quoted := string(q)
	root, err := jsonMembers(s, toks, 0)
	if err != nil {
		return "", err
	}
	var edits []jsonEdit
	i := slices.IndexFunc(root, func(m jsonMember) bool { return m.key == "theme" })
	switch {
	case i < 0:
		at := toks[0].end
		edits = append(edits, jsonEdit{at, at, "\n    \"theme\": " + quoted + ","})
	case toks[root[i].first].kind == '"':
		edits = append(edits, jsonEdit{toks[root[i].first].start, toks[root[i].first].end, quoted})
	case toks[root[i].first].kind == '{':
		inner, err := jsonMembers(s, toks, root[i].first)
		if err != nil {
			return "", err
		}
		if j := slices.IndexFunc(inner, func(m jsonMember) bool { return m.key == appearance }); j >= 0 {
			edits = append(edits, jsonEdit{toks[inner[j].first].start, toks[inner[j].last].end, quoted})
		} else {
			at := toks[root[i].first].end
			edits = append(edits, jsonEdit{at, at, fmt.Sprintf(" %q: %s,", appearance, quoted)})
		}
		if j := slices.IndexFunc(inner, func(m jsonMember) bool { return m.key == "mode" }); j >= 0 {
			edits = append(edits, jsonEdit{toks[inner[j].first].start, toks[inner[j].last].end, fmt.Sprintf("%q", appearance)})
		}
	default:
		return "", errors.New("Zed's theme setting is neither a name nor an object")
	}
	return applyJSONEdits(s, edits), nil
}

// appendJSONMember adds key as the last member of the top-level object,
// indented like the members before it.
func appendJSONMember(s, key, value string) (string, error) {
	toks, err := tokenizeJSONC(s)
	if err != nil {
		return "", err
	}
	if len(toks) == 0 || toks[0].kind != '{' {
		return "", errors.New("not a JSON object")
	}
	members, err := jsonMembers(s, toks, 0)
	if err != nil {
		return "", err
	}
	q, _ := json.Marshal(key)
	if len(members) == 0 {
		end := strings.LastIndex(s, "}")
		return s[:toks[0].end] + fmt.Sprintf("\n  %s: %s\n", q, value) + s[end:], nil
	}
	first := toks[members[0].first-2].start // the key, before its colon
	indent := s[strings.LastIndex(s[:first], "\n")+1 : first]
	at := toks[members[len(members)-1].last].end
	return s[:at] + fmt.Sprintf(",\n%s%s: %s", indent, q, value) + s[at:], nil
}
