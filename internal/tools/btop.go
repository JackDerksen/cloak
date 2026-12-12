package tools

import (
	"fmt"
	"os"

	"github.com/JackDerksen/cloak/internal/env"
)

// btop: .theme files in ~/.config/btop/themes/, selected by color_theme in
// ~/.config/btop/btop.conf. A generated theme is your viis.theme recoloured.
type Btop struct{ available }

func (Btop) ID() string                 { return "btop" }
func (Btop) Title() string              { return "btop" }
func (Btop) Marker(e *env.Env) string   { return e.Config("btop/btop.conf") }
func (b Btop) Detected(e *env.Env) bool { return exists(b.Marker(e)) }
func (Btop) Reload(Ctx) string {
	return "restart btop (if it was open, it may write its old theme back when it quits)"
}

func (b Btop) Plan(ctx Ctx) ([]Change, error) {
	var changes []Change
	name, native := ctx.Native("btop")
	if !native {
		template := ctx.Env.Config("btop/themes/viis.theme")
		text, err := os.ReadFile(template)
		if err != nil {
			return nil, fmt.Errorf("reading the btop template: %w", err)
		}
		t, err := newChange(ctx.Env.Config("btop/themes/"+Generated+".theme"), ctx.header("#")+ctx.Remap.MapText(string(text)))
		if err != nil {
			return nil, err
		}
		changes = append(changes, t)
		name = Generated
	}
	path := b.Marker(ctx.Env)
	before, err := read(path)
	if err != nil {
		return nil, err
	}
	after := setKeyLine(deref(before), "color_theme", "color_theme = "+quote(name))
	return append([]Change{{Path: path, Before: before, After: after}}, changes...), nil
}
