package tools

import (
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JackDerksen/cloak/internal/env"
)

// gowall: a wallpaper recolourer with no active theme, so cloak makes sure
// the applied theme exists in ~/.config/gowall/config.yml, built from your
// viis entry's colours. Entries cloak added are marked and kept up to date;
// any other entry, or one of gowall's own themes, is left alone.
type Gowall struct{ available }

const gowallMarker = "# Added by cloak"

func (Gowall) ID() string               { return "gowall" }
func (Gowall) Title() string            { return "gowall" }
func (Gowall) Marker(e *env.Env) string { return e.Config("gowall/config.yml") }
func (g Gowall) Detected(e *env.Env) bool {
	return exists(g.Marker(e)) || onPath("gowall")
}

func (Gowall) Reload(ctx Ctx) string {
	return fmt.Sprintf("use it as gowall convert <image> -t %s", gowallName(ctx))
}

func gowallName(ctx Ctx) string {
	if name, ok := ctx.Native("gowall"); ok {
		return name
	}
	return ctx.Theme.Slug
}

type gowallConfig struct {
	Themes []gowallTheme `yaml:"themes"`
}

type gowallTheme struct {
	Name   string   `yaml:"name"`
	Colors []string `yaml:"colors"`
}

func (g Gowall) Plan(ctx Ctx) ([]Change, error) {
	if _, native := ctx.Native("gowall"); native {
		return nil, nil
	}
	path := g.Marker(ctx.Env)
	before, err := read(path)
	if err != nil {
		return nil, err
	}
	text := deref(before)
	var config gowallConfig
	if err := yaml.Unmarshal([]byte(text), &config); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	name := gowallName(ctx)
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if text == "" {
		lines = nil
	}
	nameLine := regexp.MustCompile(`^(\s*)-\s+name:\s*["']?` + regexp.QuoteMeta(name) + `["']?\s*$`)
	at := slices.IndexFunc(lines, nameLine.MatchString)
	switch {
	case at > 0 && strings.HasPrefix(strings.TrimSpace(lines[at-1]), gowallMarker):
		// Ours: replace it below.
	case at >= 0 || slices.Contains(gowallBuiltins(), name):
		return nil, nil
	}

	var viis []string
	for _, t := range config.Themes {
		if t.Name == "viis" {
			viis = t.Colors
		}
	}
	if len(viis) == 0 {
		return nil, fmt.Errorf("%s has no viis theme to build from", path)
	}
	var colors []string
	for _, c := range viis {
		hex := ctx.Remap.MapHex(c).Hex()
		if !slices.Contains(colors, hex) {
			colors = append(colors, hex)
		}
	}

	itemIndent, colorsIndent, colorIndent := gowallIndents(lines)
	block := []string{
		fmt.Sprintf("%s%s from %q; cloak keeps this entry up to date.", itemIndent, gowallMarker, ctx.Theme.Name),
		fmt.Sprintf("%s- name: %q", itemIndent, name),
		colorsIndent + "colors:",
	}
	for _, c := range colors {
		block = append(block, fmt.Sprintf("%s- %q", colorIndent, c))
	}

	if at > 0 {
		start, end := at-1, at+1
		for end < len(lines) && (strings.TrimSpace(lines[end]) == "" ||
			len(lines[end])-len(strings.TrimLeft(lines[end], " ")) > len(itemIndent)) {
			end++
		}
		for end > at+1 && strings.TrimSpace(lines[end-1]) == "" {
			end--
		}
		lines = append(lines[:start], append(block, lines[end:]...)...)
	} else {
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "themes:") }) {
			lines = append(lines, "themes:")
		}
		lines = append(lines, block...)
	}
	after := strings.Join(lines, "\n") + "\n"

	// Check the result reads back with the new theme intact.
	var check gowallConfig
	if err := yaml.Unmarshal([]byte(after), &check); err != nil {
		return nil, fmt.Errorf("cloak made invalid YAML for %s (nothing was written): %w", path, err)
	}
	if !slices.ContainsFunc(check.Themes, func(t gowallTheme) bool {
		return t.Name == name && len(t.Colors) == len(colors)
	}) {
		return nil, fmt.Errorf("cloak could not add %s to %s cleanly; nothing was written", name, path)
	}
	return []Change{{Path: path, Before: before, After: after}}, nil
}

// gowallIndents copies the indentation of the existing theme entries.
func gowallIndents(lines []string) (item, colorsKey, color string) {
	item, colorsKey, color = "    ", "      ", "          "
	indent := func(l string) string { return l[:len(l)-len(strings.TrimLeft(l, " "))] }
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "- name:") {
			item = indent(l)
			for _, next := range lines[i+1:] {
				t := strings.TrimSpace(next)
				if t == "colors:" {
					colorsKey = indent(next)
				} else if strings.HasPrefix(t, "- ") && colorsKey != "" && len(indent(next)) > len(item) {
					color = indent(next)
					return
				}
			}
			return
		}
	}
	return
}

var gowallBuiltinNames []string

// gowallBuiltins lists the themes gowall knows, its own included.
func gowallBuiltins() []string {
	if gowallBuiltinNames == nil {
		out, _ := exec.Command("gowall", "list").Output()
		gowallBuiltinNames = strings.Fields(string(out))
		if gowallBuiltinNames == nil {
			gowallBuiltinNames = []string{}
		}
	}
	return gowallBuiltinNames
}
