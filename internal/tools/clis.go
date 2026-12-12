package tools

import (
	"fmt"

	"github.com/JackDerksen/cloak/internal/env"
	"github.com/JackDerksen/cloak/internal/theme"
)

// lx: theme files in ~/.config/lx/themes/<name>.toml, selected by the
// top-level theme key of ~/.config/lx/config.toml. lx's built-in theme is
// viis, so a generated theme is lx's own default recoloured.
type Lx struct{ available }

func (Lx) ID() string                 { return "lx" }
func (Lx) Title() string              { return "lx" }
func (Lx) Marker(e *env.Env) string   { return e.Config("lx/config.toml") }
func (l Lx) Detected(e *env.Env) bool { return exists(l.Marker(e)) }
func (Lx) Reload(Ctx) string          { return "takes effect on its next run" }

func (l Lx) Plan(ctx Ctx) ([]Change, error) {
	var changes []Change
	name, native := ctx.Native("lx")
	config, err := editTOML(l.Marker(ctx.Env), func(d *tomlDoc) error {
		switch {
		case native && name == "builtin":
			return d.Remove("", "theme")
		case native:
			return d.Set("", "theme", quote(name))
		}
		return d.Set("", "theme", quote(Generated))
	})
	if err != nil {
		return nil, err
	}
	changes = append(changes, config)
	if !native {
		text := ctx.header("#") + ctx.Remap.MapText(stripFirstLine(template("lx-default.toml")))
		t, err := newChange(ctx.Env.Config("lx/themes/"+Generated+".toml"), text)
		if err != nil {
			return nil, err
		}
		changes = append(changes, t)
	}
	return changes, nil
}

// Pomo: no themes, just colour keys in ~/.config/pomo/config.toml, written
// as 0xRRGGBB.
type Pomo struct{ available }

// pomoKeys are Pomo's colour keys with their viis values (your config as of
// December 2026).
var pomoKeys = []struct {
	table, key string
	viis       uint32
}{
	{"gradient", "start", 0x5E5C66},
	{"gradient", "end", 0xB4BEFE},
	{"ui", "text_color", 0xE2E2E3},
	{"ui", "dim_text_color", 0x27262A},
	{"ui.bar", "unfilled_color", 0x27262A},
}

func (Pomo) ID() string                 { return "pomo" }
func (Pomo) Title() string              { return "Pomo" }
func (Pomo) Marker(e *env.Env) string   { return e.Config("pomo/config.toml") }
func (p Pomo) Detected(e *env.Env) bool { return exists(p.Marker(e)) }
func (Pomo) Reload(Ctx) string          { return "takes effect next time Pomo starts" }

func (p Pomo) Plan(ctx Ctx) ([]Change, error) {
	c, err := editTOML(p.Marker(ctx.Env), func(d *tomlDoc) error {
		for _, k := range pomoKeys {
			c := ctx.Remap.Map(theme.FromUint(k.viis))
			if err := d.Set(k.table, k.key, fmt.Sprintf("0x%06X", c.Uint())); err != nil {
				return err
			}
		}
		return nil
	})
	return []Change{c}, err
}

// Scoundrel: the [theme] table of ~/.config/scoundrel/config.toml, whose
// keys are cloak's own role names, so the palette is written as it is.
// [theme.roles] and everything else in the file are the user's.
type Scoundrel struct{ available }

func (Scoundrel) ID() string                 { return "scoundrel" }
func (Scoundrel) Title() string              { return "Scoundrel" }
func (Scoundrel) Marker(e *env.Env) string   { return e.Config("scoundrel/config.toml") }
func (s Scoundrel) Detected(e *env.Env) bool { return exists(s.Marker(e)) }
func (Scoundrel) Reload(Ctx) string          { return "takes effect next time Scoundrel starts" }

func (s Scoundrel) Plan(ctx Ctx) ([]Change, error) {
	c, err := editTOML(s.Marker(ctx.Env), func(d *tomlDoc) error {
		if err := d.EnsureTable("theme"); err != nil {
			return err
		}
		for _, role := range theme.AllRoles() {
			if err := d.SetUncommenting("theme", role, quote(ctx.Theme.Palette[role].Hex())); err != nil {
				return err
			}
		}
		return nil
	})
	return []Change{c}, err
}
