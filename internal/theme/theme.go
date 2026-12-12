// Package theme holds cloak's themes: a semantic palette modelled on viis,
// optional ANSI colours, and names of themes a tool already ships that cloak
// should select instead of generating one.
package theme

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// Neutral roles, from darkest to lightest in a dark theme.
var Neutrals = []string{
	"recessed", "background", "surface", "selection", "context",
	"dark_gray", "mid_gray", "light_gray", "foreground",
}

var Accents = []string{"red", "green", "yellow", "blue", "purple", "orange"}

var LightAccents = []string{
	"light_red", "light_green", "light_yellow", "light_blue", "light_purple", "light_orange",
}

// Roles a theme must define; the rest are derived when omitted.
var required = []string{
	"background", "foreground", "dark_gray", "mid_gray", "light_gray",
	"red", "green", "yellow", "blue", "purple", "orange",
}

func AllRoles() []string {
	return slices.Concat(Neutrals, Accents, LightAccents)
}

// Palette maps every role to a colour.
type Palette map[string]Color

type Theme struct {
	Slug       string
	Name       string
	Light      bool
	Palette    Palette
	ANSI       [16]Color
	Native     map[string]string // tool id -> theme the tool already has
	Path       string            // empty for built-in themes
	sourceText string
}

func (t *Theme) Appearance() string {
	if t.Light {
		return "light"
	}
	return "dark"
}

func (t *Theme) Builtin() bool { return t.Path == "" }

// Source is the theme file's text, for `cloak new --from`.
func (t *Theme) Source() string { return t.sourceText }

//go:embed themes/*.toml
var builtin embed.FS

type rawTheme struct {
	Name       string            `toml:"name"`
	Appearance string            `toml:"appearance"`
	Palette    map[string]string `toml:"palette"`
	ANSI       []string          `toml:"ansi"`
	Native     map[string]string `toml:"native"`
}

// Viis is the reference every generated theme is translated from.
func Viis() *Theme {
	text, err := builtin.ReadFile("themes/viis.toml")
	if err != nil {
		panic(err)
	}
	t, err := Parse("viis", string(text), "", nil)
	if err != nil {
		panic("cloak: built-in viis theme: " + err.Error())
	}
	return t
}

// Parse reads a theme. reference supplies ANSI colours, translated, when
// the theme has none.
func Parse(slug, text, path string, reference *Theme) (*Theme, error) {
	var raw rawTheme
	meta, err := toml.Decode(text, &raw)
	if err != nil {
		return nil, fmt.Errorf("theme %s: %w", slug, err)
	}
	if undecoded := meta.Undecoded(); len(undecoded) > 0 {
		return nil, fmt.Errorf("theme %s: unknown key %q", slug, undecoded[0].String())
	}

	t := &Theme{Slug: slug, Name: raw.Name, Native: raw.Native, Path: path, sourceText: text}
	if t.Name == "" {
		t.Name = slug
	}
	if t.Native == nil {
		t.Native = map[string]string{}
	}
	switch raw.Appearance {
	case "", "dark":
	case "light":
		t.Light = true
	default:
		return nil, fmt.Errorf("theme %s: appearance must be \"dark\" or \"light\", not %q", slug, raw.Appearance)
	}

	given := Palette{}
	for key, value := range raw.Palette {
		if !slices.Contains(AllRoles(), key) {
			return nil, fmt.Errorf("theme %s: unknown palette role %q", slug, key)
		}
		c, ok := ParseColor(value)
		if !ok {
			return nil, fmt.Errorf("theme %s: %s = %q is not a #RRGGBB colour", slug, key, value)
		}
		given[key] = c
	}
	for _, key := range required {
		if _, ok := given[key]; !ok {
			return nil, fmt.Errorf("theme %s: palette needs %s", slug, key)
		}
	}
	t.Palette = derive(given, t.Light)

	switch {
	case raw.ANSI != nil:
		if len(raw.ANSI) != 16 {
			return nil, fmt.Errorf("theme %s: ansi needs 16 colours, found %d", slug, len(raw.ANSI))
		}
		for i, value := range raw.ANSI {
			c, ok := ParseColor(value)
			if !ok {
				return nil, fmt.Errorf("theme %s: ansi[%d] = %q is not a colour", slug, i, value)
			}
			t.ANSI[i] = c
		}
	case reference != nil:
		r := NewRemapper(reference.Palette, t.Palette)
		for i, c := range reference.ANSI {
			t.ANSI[i] = r.Map(c)
		}
	default:
		return nil, fmt.Errorf("theme %s: ansi is required", slug)
	}
	return t, nil
}

// derive fills in the optional roles from the required ones.
func derive(p Palette, light bool) Palette {
	bg, fg, dark := p["background"], p["foreground"], p["dark_gray"]
	away := Black
	if light {
		away = White
	}
	setDefault := func(key string, c Color) {
		if _, ok := p[key]; !ok {
			p[key] = c
		}
	}
	setDefault("recessed", bg.Mix(away, 0.08))
	setDefault("surface", bg.Mix(dark, 0.32))
	setDefault("selection", bg.Mix(dark, 0.3))
	setDefault("context", bg.Mix(dark, 0.76))
	for i, accent := range Accents {
		setDefault(LightAccents[i], p[accent].Mix(fg, 0.4))
	}
	return p
}

// UserDir is where your own themes live.
func UserDir(configHome string) string { return filepath.Join(configHome, "cloak", "themes") }

// LoadAll returns the built-in themes, each replaced by a user theme of the
// same name, viis first. Themes that fail to load are reported, not fatal.
func LoadAll(configHome string) ([]*Theme, []error) {
	reference := Viis()
	themes := map[string]*Theme{}
	var errs []error

	entries, _ := builtin.ReadDir("themes")
	for _, e := range entries {
		slug := strings.TrimSuffix(e.Name(), ".toml")
		text, _ := builtin.ReadFile("themes/" + e.Name())
		t, err := Parse(slug, string(text), "", reference)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		themes[slug] = t
	}

	dir := UserDir(configHome)
	userEntries, _ := os.ReadDir(dir)
	for _, e := range userEntries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".toml") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		text, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		slug := strings.TrimSuffix(e.Name(), ".toml")
		t, err := Parse(slug, string(bytes.TrimPrefix(text, []byte("\ufeff"))), path, reference)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		themes[slug] = t
	}

	list := make([]*Theme, 0, len(themes))
	for _, t := range themes {
		list = append(list, t)
	}
	sort.Slice(list, func(i, j int) bool {
		if (list[i].Slug == "viis") != (list[j].Slug == "viis") {
			return list[i].Slug == "viis"
		}
		return list[i].Slug < list[j].Slug
	})
	return list, errs
}

// Find looks a theme up by slug or display name, ignoring case.
func Find(themes []*Theme, name string) (*Theme, error) {
	for _, t := range themes {
		if strings.EqualFold(t.Slug, name) || strings.EqualFold(t.Name, name) {
			return t, nil
		}
	}
	slugs := make([]string, len(themes))
	for i, t := range themes {
		slugs[i] = t.Slug
	}
	return nil, errors.New("no theme " + fmt.Sprintf("%q", name) + "; available: " + strings.Join(slugs, ", "))
}
