package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/JackDerksen/cloak/internal/theme"
)

func lc(c theme.Color) color.Color { return lipgloss.Color(c.Hex()) }

// previewView samples the theme in its own colours: swatches, code, a
// prompt, a listing and a timer bar, roughly as Redox, Starship, lx and Pomo
// would draw them. Every span carries the theme's background, so nothing
// shows the terminal's own through the gaps.
func previewView(t *theme.Theme, width, height int) string {
	p := t.Palette
	r := theme.NewRemapper(theme.Viis().Palette, p)
	bg := lipgloss.NewStyle().Background(lc(p["background"])).Foreground(lc(p["foreground"]))
	fg := func(role string) lipgloss.Style { return bg.Foreground(lc(p[role])) }
	viis := func(hex string) lipgloss.Style { return bg.Foreground(lc(r.MapHex(hex))) }
	swatch := func(c theme.Color, w int) string {
		return lipgloss.NewStyle().Background(lc(c)).Render(strings.Repeat(" ", w))
	}
	gap := bg.Render(" ")
	row := func(roles []string) string {
		var b strings.Builder
		for _, k := range roles {
			b.WriteString(swatch(p[k], 4) + gap)
		}
		return b.String()
	}
	line := func(parts ...string) string { return strings.Join(parts, "") }
	space := func(n int) string { return bg.Render(strings.Repeat(" ", n)) }

	var ansiRow strings.Builder
	for _, c := range t.ANSI {
		ansiRow.WriteString(swatch(c, 2))
	}

	kw := fg("foreground").Bold(true)
	ty := fg("light_blue").Italic(true)
	punct := fg("light_gray")
	comment := fg("light_gray").Italic(true)

	perm := func(exec bool) string {
		x := fg("light_gray").Render("-")
		if exec {
			x = fg("light_purple").Render("x")
		}
		return line(fg("light_gray").Render("-"), fg("light_blue").Render("r"), fg("light_orange").Render("w"), x,
			bg.Render("  4.2"), fg("light_yellow").Render("k"), space(2))
	}

	// Pomo's bar, its gradient translated as Pomo's config is.
	start, end, unfilled := r.MapHex("#5E5C66"), r.MapHex("#B4BEFE"), r.MapHex("#27262A")
	bar := bg.Render("Focus  ")
	for i := range 15 {
		c := unfilled
		if i < 10 {
			c = start.Mix(end, float64(i)/9)
		}
		bar += swatch(c, 2) + gap
	}

	lines := []string{
		line(bg.Bold(true).Render(t.Name), fg("light_gray").Render("  "+t.Appearance())),
		"",
		row(theme.Neutrals[1:]),
		row(theme.Accents),
		row(theme.LightAccents),
		ansiRow.String(),
		"",
		comment.Render("// Apply one theme to every tool"),
		line(kw.Render("fn "), fg("blue").Render("apply"), punct.Render("("), bg.Render("theme"),
			punct.Render(": &"), ty.Render("Theme"), punct.Render(") -> "), ty.Render("Result"), punct.Render(" {")),
		line(kw.Render("    let "), bg.Render("tools"), punct.Render(" = ["), fg("green").Render(`"redox"`),
			punct.Render(", "), fg("green").Render(`"zed"`), punct.Render("];")),
		line(bg.Render("    write"), punct.Render("("), bg.Render("tools"), punct.Render(", "), fg("orange").Render("42"),
			punct.Render(")"), fg("red").Render("?"), space(2), fg("purple").Bold(true).Render("// TODO")),
		punct.Render("}"),
		"",
		// Your Starship prompt, recoloured as Starship's config is.
		line(viis("#5F5C66").Bold(true).Render("~/dev/cloak"), space(1), viis("#333137").Render("main"),
			space(1), viis("#BCF092").Render("+1")),
		line(viis("#B4BEFE").Render(">"), space(1), bg.Render("lx -l")),
		line(perm(true), fg("blue").Bold(true).Render("src/")),
		line(perm(true), fg("red").Bold(true).Render("install.sh")),
		line(perm(false), bg.Render("README.md")),
		line(perm(false), fg("light_gray").Render(".gitignore")),
		"",
		bar,
	}
	for i, l := range lines {
		if l == "" {
			lines[i] = space(1)
		}
	}
	// In a short terminal, keep the top of the preview and its padding.
	if rows := max(height-2, 1); len(lines) > rows {
		lines = lines[:rows]
	}
	return bg.Padding(1, 2).Width(width).Height(height).MaxHeight(height).Render(strings.Join(lines, "\n"))
}
