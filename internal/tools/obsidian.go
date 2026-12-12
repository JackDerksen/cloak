package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/JackDerksen/cloak/internal/env"
	"github.com/JackDerksen/cloak/internal/theme"
)

// Obsidian: a CSS snippet, .obsidian/snippets/cloak.css, in every vault
// Obsidian knows, switched on in that vault's appearance.json. It sets both
// Obsidian's own colour variables and Minimal's, so it works over the
// default theme and over Minimal alike.
//
// The snippet holds a block for dark mode and one for light; applying a
// theme rewrites only the block for its appearance, like Carbon's theme
// pairs. A vault whose .obsidian folder git would track is left alone, so
// theme files never end up in a project's history.
type Obsidian struct{ available }

const obsidianSnippet = "cloak"

func (Obsidian) ID() string    { return "obsidian" }
func (Obsidian) Title() string { return "Obsidian" }
func (Obsidian) Marker(e *env.Env) string {
	for _, p := range []string{e.Home + "/Library/Application Support/obsidian/obsidian.json", e.Config("obsidian/obsidian.json")} {
		if exists(p) {
			return p
		}
	}
	return e.Home + "/Library/Application Support/obsidian/obsidian.json"
}
func (o Obsidian) Detected(e *env.Env) bool { return exists(o.Marker(e)) }
func (Obsidian) Reload(Ctx) string {
	return "Obsidian picks up the snippet as it changes; the first time, run Reload app without saving"
}

func (o Obsidian) Plan(ctx Ctx) ([]Change, error) {
	vaults, err := obsidianVaults(o.Marker(ctx.Env))
	if err != nil {
		return nil, err
	}
	var changes []Change
	for _, vault := range vaults {
		if obsidianTracked(vault) {
			continue
		}
		dir := filepath.Join(vault, ".obsidian")
		if !exists(dir) {
			continue
		}
		snippetPath := filepath.Join(dir, "snippets", obsidianSnippet+".css")
		old, err := read(snippetPath)
		if err != nil {
			return nil, err
		}
		snippet, err := newChange(snippetPath, obsidianCSS(ctx.Theme, deref(old)))
		if err != nil {
			return nil, err
		}
		appearancePath := filepath.Join(dir, "appearance.json")
		appearance, err := read(appearancePath)
		if err != nil {
			return nil, err
		}
		text, err := enableObsidianSnippet(deref(appearance))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", appearancePath, err)
		}
		changes = append(changes, snippet, Change{Path: appearancePath, Before: appearance, After: text})
	}
	return changes, nil
}

// obsidianVaults lists the vault folders obsidian.json records, sorted.
func obsidianVaults(path string) ([]string, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var config struct {
		Vaults map[string]struct {
			Path string `json:"path"`
		} `json:"vaults"`
	}
	if err := json.Unmarshal(text, &config); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var vaults []string
	for _, v := range config.Vaults {
		if v.Path != "" {
			vaults = append(vaults, v.Path)
		}
	}
	sort.Strings(vaults)
	return vaults, nil
}

// obsidianTracked reports whether the vault sits in a git work tree that
// does not ignore its .obsidian folder.
func obsidianTracked(vault string) bool {
	for dir := vault; ; dir = filepath.Dir(dir) {
		if exists(filepath.Join(dir, ".git")) {
			// check-ignore exits 0 when the path is ignored.
			return exec.Command("git", "-C", vault, "check-ignore", "-q", ".obsidian").Run() != nil
		}
		if parent := filepath.Dir(dir); parent == dir {
			return false
		}
	}
}

// enableObsidianSnippet adds cloak to appearance.json's enabledCssSnippets.
func enableObsidianSnippet(text string) (string, error) {
	if strings.TrimSpace(text) == "" {
		text = "{}"
	}
	var appearance map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &appearance); err != nil {
		return "", err
	}
	var enabled []string
	if raw, ok := appearance["enabledCssSnippets"]; ok {
		if err := json.Unmarshal(raw, &enabled); err != nil {
			return "", fmt.Errorf("enabledCssSnippets: %w", err)
		}
		for _, name := range enabled {
			if name == obsidianSnippet {
				return text, nil
			}
		}
	}
	value, _ := json.Marshal(append(enabled, obsidianSnippet))
	if _, ok := appearance["enabledCssSnippets"]; ok {
		return setJSONMember(text, "enabledCssSnippets", string(value))
	}
	return appendJSONMember(text, "enabledCssSnippets", string(value))
}

var obsidianBlock = regexp.MustCompile(`(?s)/\* cloak (dark|light):.*?/\* cloak (?:dark|light) end \*/\n?`)

// obsidianCSS is the snippet with t's block replacing the block for its
// appearance in old, keeping the other.
func obsidianCSS(t *theme.Theme, old string) string {
	blocks := map[string]string{}
	for _, m := range obsidianBlock.FindAllStringSubmatch(old, -1) {
		blocks[m[1]] = strings.TrimRight(m[0], "\n")
	}
	blocks[t.Appearance()] = obsidianBlockFor(t)
	var b strings.Builder
	b.WriteString("/* Written by cloak. Each applied theme rewrites the block for its appearance\n" +
		"   (dark or light) and keeps the other. :not(#cloak) outranks theme selectors. */\n")
	for _, mode := range []string{"dark", "light"} {
		if block, ok := blocks[mode]; ok {
			b.WriteString("\n" + block + "\n")
		}
	}
	return b.String()
}

func obsidianBlockFor(t *theme.Theme) string {
	p := t.Palette
	hex := func(role string) string { return p[role].Hex() }
	rgb := func(c theme.Color) string { return fmt.Sprintf("%d, %d, %d", c.R, c.G, c.B) }
	alpha := func(role string, a float64) string { return fmt.Sprintf("rgba(%s, %.2f)", rgb(p[role]), a) }
	muted := p["foreground"].Mix(p["light_gray"], 0.5).Hex()

	vars := [][2]string{
		// Minimal's variables.
		{"--bg1", hex("background")}, {"--bg2", hex("recessed")}, {"--bg3", hex("context")},
		{"--ui1", hex("dark_gray")}, {"--ui2", hex("mid_gray")}, {"--ui3", hex("light_gray")},
		{"--tx1", hex("foreground")}, {"--tx2", muted}, {"--tx3", hex("light_gray")},
		{"--hl1", alpha("purple", 0.25)}, {"--hl2", alpha("yellow", 0.30)},
		{"--ax1", hex("purple")}, {"--ax2", hex("light_purple")}, {"--ax3", hex("purple")},
		// Obsidian's own.
		{"--background-primary", hex("background")}, {"--background-primary-alt", hex("surface")},
		{"--background-secondary", hex("recessed")}, {"--background-secondary-alt", hex("surface")},
		{"--background-modifier-border", hex("dark_gray")}, {"--background-modifier-border-hover", hex("mid_gray")},
		{"--background-modifier-border-focus", hex("light_gray")}, {"--background-modifier-hover", alpha("foreground", 0.06)},
		{"--background-modifier-active-hover", alpha("purple", 0.15)},
		{"--text-normal", hex("foreground")}, {"--text-muted", muted}, {"--text-faint", hex("light_gray")},
		{"--text-accent", hex("purple")}, {"--text-accent-hover", hex("light_purple")}, {"--text-on-accent", hex("background")},
		{"--interactive-accent", hex("purple")}, {"--interactive-accent-hover", hex("light_purple")},
		{"--text-selection", alpha("purple", 0.25)}, {"--text-highlight-bg", alpha("yellow", 0.30)},
		{"--caret-color", hex("foreground")},
		{"--code-background", hex("surface")}, {"--code-normal", hex("foreground")}, {"--code-comment", hex("light_gray")},
		{"--code-function", hex("blue")}, {"--code-keyword", hex("red")}, {"--code-string", hex("green")},
		{"--code-value", hex("purple")}, {"--code-property", hex("orange")}, {"--code-tag", hex("red")},
		{"--code-operator", hex("foreground")}, {"--code-punctuation", hex("foreground")}, {"--code-important", hex("orange")},
	}
	for _, c := range [][2]string{
		{"red", "red"}, {"orange", "orange"}, {"yellow", "yellow"}, {"green", "green"},
		{"cyan", "blue"}, {"blue", "light_blue"}, {"purple", "purple"}, {"pink", "light_red"},
	} {
		vars = append(vars, [2]string{"--color-" + c[0], hex(c[1])}, [2]string{"--color-" + c[0] + "-rgb", rgb(p[c[1]])})
	}

	mode := t.Appearance()
	var b strings.Builder
	fmt.Fprintf(&b, "/* cloak %s: %s */\nbody.theme-%s:not(#cloak) {\n", mode, t.Name, mode)
	for _, v := range vars {
		fmt.Fprintf(&b, "  %s: %s;\n", v[0], v[1])
	}
	fmt.Fprintf(&b, "}\n/* cloak %s end */", mode)
	return b.String()
}
