package tools

import (
	"fmt"
	"os"
	"strings"

	"github.com/JackDerksen/cloak/internal/env"
)

// Starship, fzf and skim read their colours from the environment, so cloak
// writes their generated configs to ~/.config/cloak/generated/ and a small
// env.sh that points them there. Source env.sh from your shell's startup
// file once; after that, applying a theme needs no shell changes.

const envScript = `# Written by cloak. Source it from your shell's startup file, after anything
# else that sets these variables:
#
#     source ~/.config/cloak/env.sh
#
# Starship, fzf and skim re-read their files, so open shells follow each apply.
_cloak="$HOME/.config/cloak/generated"
[ -r "$_cloak/starship.toml" ] && export STARSHIP_CONFIG="$_cloak/starship.toml"
[ -r "$_cloak/fzf" ] && export FZF_DEFAULT_OPTS_FILE="$_cloak/fzf"
if [ -r "$_cloak/skim" ]; then
  export SKIM_OPTIONS_FILE="$_cloak/skim"
  # Older cloaks exported the colours here, which skim lets override the file.
  case "$SKIM_DEFAULT_OPTIONS" in --color=bg:*) unset SKIM_DEFAULT_OPTIONS ;; esac
fi
unset _cloak
`

func envScriptPath(e *env.Env) string { return e.Config("cloak/env.sh") }

func generatedPath(e *env.Env, name string) string { return e.Config("cloak/generated/" + name) }

// shellChanges writes a generated file plus env.sh, which every shell tool
// shares (apply writes it once).
func shellChanges(ctx Ctx, name, text string) ([]Change, error) {
	gen, err := newChange(generatedPath(ctx.Env, name), text)
	if err != nil {
		return nil, err
	}
	script, err := newChange(envScriptPath(ctx.Env), envScript)
	if err != nil {
		return nil, err
	}
	return []Change{gen, script}, nil
}

// shellHint says how a shell picks the change up, noticing when no startup
// file sources env.sh yet.
func shellHint(ctx Ctx, then string) string {
	for _, rc := range []string{".zshrc", ".zshenv", ".bashrc", ".bash_profile", ".config/fish/config.fish"} {
		if b, err := os.ReadFile(ctx.Env.Home + "/" + rc); err == nil && strings.Contains(string(b), "cloak/env.sh") {
			return then
		}
	}
	return "add `source ~/.config/cloak/env.sh` to your shell's startup file, then " + then
}

// Starship: your ~/.config/starship.toml stays the viis original and the
// template; the recoloured copy is what Starship reads.
type Starship struct{ available }

func (Starship) ID() string                 { return "starship" }
func (Starship) Title() string              { return "Starship" }
func (Starship) Marker(e *env.Env) string   { return e.Config("starship.toml") }
func (s Starship) Detected(e *env.Env) bool { return exists(s.Marker(e)) }
func (Starship) Reload(ctx Ctx) string      { return shellHint(ctx, "the next prompt uses it") }

func (s Starship) Plan(ctx Ctx) ([]Change, error) {
	text, err := os.ReadFile(s.Marker(ctx.Env))
	if err != nil {
		return nil, err
	}
	header := ctx.header("#") + "# Edit ~/.config/starship.toml instead, in viis colours, then apply again.\n\n"
	return shellChanges(ctx, "starship.toml", header+ctx.Remap.MapText(string(text)))
}

// skimViis is the viis skim colour scheme (from your .zshrc as of December
// 2026), as skim names each role.
var skimViis = [][2]string{
	{"bg", "#1A191C"}, {"current_bg", "#2D2B30"}, {"fg", "#67656F"}, {"current", "#E2E2E3"},
	{"matched", "#FC808F"}, {"matched_bg", "#1A191C"}, {"current_match", "#9BE3ED"},
	{"current_match_bg", "#2D2B30"}, {"spinner", "#9BE3ED"}, {"header", "#FC808F"},
	{"info", "#333138"}, {"cursor", "#9BE3ED"}, {"selected", "#B4BEFE"},
	{"prompt", "#67656F"}, {"border", "#222125"},
}

// fzfNames maps skim's roles to fzf's, so both match.
var fzfNames = map[string]string{
	"bg": "bg", "current_bg": "bg+", "fg": "fg", "current": "fg+", "matched": "hl",
	"current_match": "hl+", "spinner": "spinner", "header": "header", "info": "info",
	"cursor": "pointer", "selected": "marker", "prompt": "prompt", "border": "border",
}

func colorOption(ctx Ctx, rename func(string) (string, bool)) string {
	var parts []string
	for _, kv := range skimViis {
		if name, ok := rename(kv[0]); ok {
			parts = append(parts, fmt.Sprintf("%s:%s", name, ctx.Remap.MapHex(kv[1]).Hex()))
		}
	}
	return "--color=" + strings.Join(parts, ",")
}

type Fzf struct{ available }

func (Fzf) ID() string               { return "fzf" }
func (Fzf) Title() string            { return "fzf" }
func (Fzf) Marker(e *env.Env) string { return generatedPath(e, "fzf") }
func (Fzf) Detected(*env.Env) bool   { return onPath("fzf") }
func (Fzf) Reload(ctx Ctx) string    { return shellHint(ctx, "fzf uses it on its next run") }

func (Fzf) Plan(ctx Ctx) ([]Change, error) {
	opt := colorOption(ctx, func(k string) (string, bool) { n, ok := fzfNames[k]; return n, ok })
	return shellChanges(ctx, "fzf", opt+"\n")
}

type Skim struct{ available }

func (Skim) ID() string               { return "skim" }
func (Skim) Title() string            { return "skim" }
func (Skim) Marker(e *env.Env) string { return generatedPath(e, "skim") }
func (Skim) Detected(*env.Env) bool   { return onPath("sk") }
func (Skim) Reload(ctx Ctx) string    { return shellHint(ctx, "skim uses it on its next run") }

// Skim's options file (skim 3.1 and later) treats # as a comment, so each #
// of a colour is written ##.
func (Skim) Plan(ctx Ctx) ([]Change, error) {
	opt := colorOption(ctx, func(k string) (string, bool) { return k, true })
	return shellChanges(ctx, "skim", ctx.header("#")+strings.ReplaceAll(opt, "#", "##")+"\n")
}
