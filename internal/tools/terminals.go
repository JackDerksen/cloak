package tools

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"

	"github.com/JackDerksen/cloak/internal/env"
	"github.com/JackDerksen/cloak/internal/theme"
)

// Carbon: theme = "<name>" in ~/.config/carbon/config.toml picks a built-in
// theme or a file in ~/.config/carbon/themes/. The key may also hold one
// theme for each system appearance, "light:<name>,dark:<name>"; cloak then
// changes only the half matching the theme's appearance. A generated theme
// is Carbon's own viis theme recoloured.
//
// This targets Carbon's theme engine as of December 2026 (still in
// progress). Builds from before it reject the theme key, so cloak skips
// Carbon until an installed build supports themes.
type Carbon struct{}

// carbonDefault is the theme Carbon uses when config.toml names none.
const carbonDefault = "viis"

func (Carbon) ID() string               { return "carbon" }
func (Carbon) Title() string            { return "Carbon" }
func (Carbon) Marker(e *env.Env) string { return e.Config("carbon/config.toml") }
func (c Carbon) Detected(e *env.Env) bool {
	return exists(c.Marker(e)) || len(carbonApps(e)) > 0
}

func (c Carbon) Reload(ctx Ctx) string {
	hint := "quit and reopen Carbon (shells keep running)"
	if carbonCurrent(c.Marker(ctx.Env)).paired() {
		hint += fmt.Sprintf("; it shows %s in %s mode", ctx.Theme.Name, ctx.Theme.Appearance())
	}
	if name, ok := ctx.Native("carbon"); ok && !carbonKnowsTheme(ctx.Env, name) {
		hint += fmt.Sprintf("; this Carbon has no %q yet, so cloak made one", name)
	}
	return hint
}

func (Carbon) Unavailable(e *env.Env) string {
	apps := carbonApps(e)
	if len(apps) == 0 {
		return ""
	}
	for _, app := range apps {
		if carbonHasThemes(app) {
			return ""
		}
	}
	return "the installed Carbon has no themes yet; `make update` in Carbon installs one that does"
}

func (c Carbon) Plan(ctx Ctx) ([]Change, error) {
	var changes []Change
	path := c.Marker(ctx.Env)
	current := carbonCurrent(path)

	// A pair keeps a generated theme for each appearance, so generating one
	// does not change the other half.
	generated := Generated
	if current.paired() {
		generated += "-" + ctx.Theme.Appearance()
	}
	name, native := carbonNative(ctx)
	if !native {
		name = generated
	}
	next := carbonChoice{name, name}
	if current.paired() {
		next = current
		if ctx.Theme.Light {
			next.light = name
		} else {
			next.dark = name
		}
	}

	config, err := editTOML(path, func(d *tomlDoc) error {
		value := next.String()
		if value == current.String() {
			return nil
		}
		// Choosing the default means removing the choice, unless the line
		// carries a comment worth keeping.
		if strings.EqualFold(value, carbonDefault) && !d.HasComment("", "theme") {
			return d.Remove("", "theme")
		}
		return d.Set("", "theme", quote(value))
	})
	if err != nil {
		return nil, err
	}
	if config.Before != nil || strings.TrimSpace(config.After) != "" {
		changes = append(changes, config)
	}
	if !native {
		doc := parseTOMLDoc(ctx.header("#") + ctx.Remap.MapText(stripFirstLine(template("carbon-viis.toml"))))
		if err := doc.Set("", "palette", ansiArray(ctx.Theme.ANSI)); err != nil {
			return nil, err
		}
		themePath := ctx.Env.Config("carbon/themes/" + generated + ".toml")
		if err := validTOML(doc.String(), themePath); err != nil {
			return nil, err
		}
		t, err := newChange(themePath, doc.String())
		if err != nil {
			return nil, err
		}
		changes = append(changes, t)
	}
	return changes, nil
}

// carbonChoice is Carbon's theme key: one theme for both appearances, or a
// light and a dark one.
type carbonChoice struct{ light, dark string }

func (c carbonChoice) paired() bool { return c.light != c.dark }

// String writes the key as Carbon does: a pair of one theme is just its name.
func (c carbonChoice) String() string {
	if !c.paired() {
		return c.dark
	}
	return "light:" + c.light + ",dark:" + c.dark
}

// parseCarbonChoice reads the key as Carbon does. A value Carbon would
// reject is kept whole, as one name, so cloak replaces it rather than
// guessing at it.
func parseCarbonChoice(text string) carbonChoice {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "light:") && !strings.HasPrefix(text, "dark:") {
		return carbonChoice{text, text}
	}
	var c carbonChoice
	for part := range strings.SplitSeq(text, ",") {
		appearance, name, _ := strings.Cut(strings.TrimSpace(part), ":")
		name = strings.TrimSpace(name)
		switch {
		case name == "":
			return carbonChoice{text, text}
		case appearance == "light" && c.light == "":
			c.light = name
		case appearance == "dark" && c.dark == "":
			c.dark = name
		default:
			return carbonChoice{text, text}
		}
	}
	if c.light == "" || c.dark == "" {
		return carbonChoice{text, text}
	}
	return c
}

// carbonCurrent is the theme config.toml chooses now: the default when it
// names none or cannot be read.
func carbonCurrent(path string) carbonChoice {
	var config struct {
		Theme string `toml:"theme"`
	}
	if text, err := read(path); err == nil && text != nil {
		if _, err := toml.Decode(*text, &config); err == nil && config.Theme != "" {
			return parseCarbonChoice(config.Theme)
		}
	}
	return carbonChoice{carbonDefault, carbonDefault}
}

func carbonApps(e *env.Env) []string {
	var apps []string
	for _, p := range []string{systemApplications + "/Carbon.app", e.Home + "/Applications/Carbon.app"} {
		if exists(p) {
			apps = append(apps, p)
		}
	}
	return apps
}

// systemApplications is where macOS installs apps for every user. Tests
// point it elsewhere.
var systemApplications = "/Applications"

var carbonBinaries sync.Map

// carbonBinary is an installed Carbon's executable, read once: it is large,
// and plans ask about it for every theme.
func carbonBinary(app string) string {
	if v, ok := carbonBinaries.Load(app); ok {
		return v.(string)
	}
	b, _ := os.ReadFile(app + "/Contents/MacOS/Carbon")
	carbonBinaries.Store(app, string(b))
	return string(b)
}

// carbonHasThemes reports whether a Carbon build knows theme keys, judged by
// a key only the theme engine has.
func carbonHasThemes(app string) bool {
	return strings.Contains(carbonBinary(app), "ui-accent-2")
}

// carbonKnowsTheme reports whether Carbon can load a theme by this name: a
// file in the user's Carbon themes, or one the installed build carries. A
// build embeds each of its themes as themes/<name>.toml. With no installed
// build to look at, cloak trusts the name.
func carbonKnowsTheme(e *env.Env, name string) bool {
	if strings.EqualFold(name, carbonDefault) {
		return true
	}
	for _, f := range []string{name + ".toml", name} {
		if exists(e.Config("carbon/themes/" + f)) {
			return true
		}
	}
	apps := carbonApps(e)
	for _, app := range apps {
		if strings.Contains(carbonBinary(app), "themes/"+name+".toml") {
			return true
		}
	}
	return len(apps) == 0
}

// carbonNative is the built-in theme to choose for ctx.Theme, if the
// installed Carbon has it.
func carbonNative(ctx Ctx) (string, bool) {
	name, ok := ctx.Native("carbon")
	return name, ok && carbonKnowsTheme(ctx.Env, name)
}

// Ghostty: theme files in ~/.config/ghostty/themes/, selected by the
// theme = ... line of ~/.config/ghostty/config.
type Ghostty struct{ available }

func (Ghostty) ID() string                 { return "ghostty" }
func (Ghostty) Title() string              { return "Ghostty" }
func (Ghostty) Marker(e *env.Env) string   { return e.Config("ghostty/config") }
func (g Ghostty) Detected(e *env.Env) bool { return exists(g.Marker(e)) }
func (Ghostty) Reload(Ctx) string          { return "choose Reload Configuration in Ghostty" }

func (g Ghostty) Plan(ctx Ctx) ([]Change, error) {
	var changes []Change
	name, native := ctx.Native("ghostty")
	if !native {
		t, err := newChange(ctx.Env.Config("ghostty/themes/"+Generated), ghosttyTheme(ctx))
		if err != nil {
			return nil, err
		}
		changes = append(changes, t)
		name = Generated
	}
	path := g.Marker(ctx.Env)
	before, err := read(path)
	if err != nil {
		return nil, err
	}
	after := setKeyLine(deref(before), "theme", "theme = "+name)
	return append([]Change{{Path: path, Before: before, After: after}}, changes...), nil
}

func ghosttyTheme(ctx Ctx) string {
	p := ctx.Theme.Palette
	hex := func(c theme.Color) string { return strings.ToLower(c.Hex()) }
	var b strings.Builder
	b.WriteString(ctx.header("#"))
	fmt.Fprintf(&b, "background = %s\nforeground = %s\n\n", hex(p["background"]), hex(p["foreground"]))
	fmt.Fprintf(&b, "selection-background = %s\nselection-foreground = %s\n\n", hex(ctx.Remap.MapHex("#2D2B30")), hex(p["foreground"]))
	fmt.Fprintf(&b, "cursor-color = %s\ncursor-text = %s\n\n", hex(p["foreground"]), hex(p["background"]))
	for i, c := range ctx.Theme.ANSI {
		if i == 8 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "palette = %d=%s\n", i, hex(c))
	}
	return b.String()
}

// setKeyLine replaces the first `key = ...` line of a key = value config
// (Ghostty's, btop's) with line, or appends it.
func setKeyLine(text, key, line string) string {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if text == "" {
		lines = nil
	}
	found := false
	for i, l := range lines {
		k, _, ok := strings.Cut(l, "=")
		if ok && strings.TrimSpace(k) == key {
			lines[i] = line
			found = true
			break
		}
	}
	if !found {
		lines = append(lines, line)
	}
	out := strings.Join(lines, "\n")
	if text == "" || strings.HasSuffix(text, "\n") {
		out += "\n"
	}
	return out
}
