package tools

import (
	"strings"

	"github.com/JackDerksen/cloak/internal/env"
	"github.com/JackDerksen/cloak/internal/theme"
)

// Codex: two things in ~/.codex/config.toml.
//
//   - The CLI's syntax theme, [tui] theme: one Codex ships, or a .tmTheme
//     that cloak writes to ~/.codex/themes/.
//   - The desktop app's window colours, [desktop.appearanceDarkChromeTheme]
//     and its light twin. Like Carbon's theme pairs, cloak changes only the
//     one matching the theme's appearance, and only if the desktop app has
//     written its settings here.
type Codex struct{ available }

func (Codex) ID() string                 { return "codex" }
func (Codex) Title() string              { return "Codex" }
func (Codex) Marker(e *env.Env) string   { return e.Home + "/.codex/config.toml" }
func (c Codex) Detected(e *env.Env) bool { return exists(c.Marker(e)) }
func (Codex) Reload(Ctx) string {
	return "new Codex CLI sessions use it; restart the Codex app"
}

// codexViisDark is your dark window theme as the Codex app saved it in
// December 2026. Lowercase, as Codex writes colours.
var codexViisDark = [][2]string{
	{"accent", "#b4befe"}, {"ink", "#e2e2e3"}, {"surface", "#1a191c"},
}

// codexDefaultSemantic is Codex's own dark diff and skill colours, which
// your viis window theme kept. Other themes use their own.
var codexDefaultSemantic = [][2]string{
	{"diffAdded", "#40c977"}, {"diffRemoved", "#fa423e"}, {"skill", "#ad7bf9"},
}

func (c Codex) Plan(ctx Ctx) ([]Change, error) {
	var changes []Change
	themeName, native := ctx.Native("codex")
	if !native {
		themeName = Generated
		path := ctx.Env.Home + "/.codex/themes/" + Generated + ".tmTheme"
		text := tmTheme(ctx.Theme, Generated)
		if err := validXML(text, path); err != nil {
			return nil, err
		}
		t, err := newChange(path, text)
		if err != nil {
			return nil, err
		}
		changes = append(changes, t)
	}

	config, err := editTOML(c.Marker(ctx.Env), func(d *tomlDoc) error {
		if err := d.Set("tui", "theme", quote(themeName)); err != nil {
			return err
		}
		if s, err := d.section("desktop"); err != nil || s == nil {
			return err // no desktop app settings to recolour
		}
		table := "desktop.appearanceDarkChromeTheme"
		if ctx.Theme.Light {
			table = "desktop.appearanceLightChromeTheme"
		}
		for _, kv := range codexChrome(ctx) {
			if err := d.Set(table, kv[0], quote(kv[1])); err != nil {
				return err
			}
		}
		for _, kv := range codexSemantic(ctx) {
			if err := d.Set(table+".semanticColors", kv[0], quote(kv[1])); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return append([]Change{config}, changes...), nil
}

// codexChrome is the window's accent, text and background. A dark theme
// translates your viis values; a light one has no viis original to
// translate, so it takes the theme's own roles.
func codexChrome(ctx Ctx) [][2]string {
	if ctx.Theme.Light {
		p := ctx.Theme.Palette
		return [][2]string{
			{"accent", codexHex(p["purple"])}, {"ink", codexHex(p["foreground"])}, {"surface", codexHex(p["background"])},
		}
	}
	return codexRemap(ctx, codexViisDark)
}

func codexSemantic(ctx Ctx) [][2]string {
	if ctx.Theme.Slug == "viis" {
		return codexDefaultSemantic
	}
	p := ctx.Theme.Palette
	return [][2]string{
		{"diffAdded", codexHex(p["green"])}, {"diffRemoved", codexHex(p["red"])}, {"skill", codexHex(p["purple"])},
	}
}

func codexRemap(ctx Ctx, values [][2]string) [][2]string {
	out := make([][2]string, len(values))
	for i, kv := range values {
		out[i] = [2]string{kv[0], codexHex(ctx.Remap.MapHex(kv[1]))}
	}
	return out
}

func codexHex(c theme.Color) string { return strings.ToLower(c.Hex()) }
