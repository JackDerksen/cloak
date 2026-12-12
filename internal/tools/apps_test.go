package tools

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/JackDerksen/cloak/internal/env"
	"github.com/JackDerksen/cloak/internal/theme"
)

func testCtx(t *testing.T, e *env.Env, slug string) Ctx {
	t.Helper()
	themes, _ := theme.LoadAll(e.ConfigHome())
	th, err := theme.Find(themes, slug)
	if err != nil {
		t.Fatal(err)
	}
	return Ctx{Env: e, Theme: th, Remap: theme.NewRemapper(theme.Viis().Palette, th.Palette)}
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func changeAt(t *testing.T, changes []Change, path string) string {
	t.Helper()
	for _, c := range changes {
		if c.Path == path {
			return c.After
		}
	}
	t.Fatalf("no change to %s", path)
	return ""
}

const codexConfig = `model = "x"

[desktop]
sansFontSize = 16

[desktop.appearanceLightChromeTheme]
accent = "#b4befe"
ink = "#0d0d0d"
surface = "#ffffff"

[desktop.appearanceLightChromeTheme.semanticColors]
diffAdded = "#00a240"

[desktop.appearanceDarkChromeTheme]
accent = "#b4befe"
ink = "#e2e2e3"
surface = "#1a191c"

[desktop.appearanceDarkChromeTheme.semanticColors]
diffAdded = "#40c977"
diffRemoved = "#fa423e"
skill = "#ad7bf9"

[tui]
screen_reader_detection_done = true
`

func TestCodexNativeDarkTheme(t *testing.T) {
	e := &env.Env{Home: t.TempDir()}
	path := e.Home + "/.codex/config.toml"
	writeFile(t, path, codexConfig)
	changes, err := Codex{}.Plan(testCtx(t, e, "gruvbox-dark"))
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 {
		t.Fatalf("a theme Codex ships needs no .tmTheme, got %d changes", len(changes))
	}
	got := changeAt(t, changes, path)
	for _, want := range []string{
		"[tui]\nscreen_reader_detection_done = true\ntheme = \"gruvbox-dark\"",
		"[desktop.appearanceDarkChromeTheme]\naccent = \"#d3869b\"\nink = \"#ebdbb2\"\nsurface = \"#282828\"",
		"diffAdded = \"#b8bb26\"\ndiffRemoved = \"#fb4934\"\nskill = \"#d3869b\"",
		"[desktop.appearanceLightChromeTheme]\naccent = \"#b4befe\"\nink = \"#0d0d0d\"", // the other half kept
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestCodexViisRoundTrip(t *testing.T) {
	e := &env.Env{Home: t.TempDir()}
	path := e.Home + "/.codex/config.toml"
	writeFile(t, path, codexConfig)
	changes, err := Codex{}.Plan(testCtx(t, e, "viis"))
	if err != nil {
		t.Fatal(err)
	}
	got := changeAt(t, changes, path)
	if want := strings.Replace(codexConfig, "screen_reader_detection_done = true\n", "screen_reader_detection_done = true\ntheme = \"cloak\"\n", 1); got != want {
		t.Errorf("viis should only point the CLI at its generated theme, got\n%s", got)
	}
	tm := changeAt(t, changes, e.Home+"/.codex/themes/cloak.tmTheme")
	if err := validXML(tm, "cloak.tmTheme"); err != nil || !strings.Contains(tm, "<string>#1A191C</string>") {
		t.Errorf("bad tmTheme (%v):\n%s", err, tm)
	}
}

func TestCodexWithoutDesktopSettings(t *testing.T) {
	e := &env.Env{Home: t.TempDir()}
	path := e.Home + "/.codex/config.toml"
	writeFile(t, path, "model = \"x\"\n")
	changes, err := Codex{}.Plan(testCtx(t, e, "dracula"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := changeAt(t, changes, path), "model = \"x\"\n\n[tui]\ntheme = \"dracula\"\n"; got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func obsidianSetup(t *testing.T, vaults map[string]string) *env.Env {
	t.Helper()
	e := &env.Env{Home: t.TempDir()}
	config := map[string]map[string]map[string]string{"vaults": {}}
	for id, appearance := range vaults {
		dir := filepath.Join(e.Home, id)
		writeFile(t, filepath.Join(dir, ".obsidian/appearance.json"), appearance)
		config["vaults"][id] = map[string]string{"path": dir}
	}
	b, _ := json.Marshal(config)
	writeFile(t, e.Home+"/Library/Application Support/obsidian/obsidian.json", string(b))
	return e
}

func TestObsidianPairsAndEnables(t *testing.T) {
	e := obsidianSetup(t, map[string]string{
		"notes": "{\n  \"cssTheme\": \"Minimal\",\n  \"translucency\": false\n}",
		"other": "{\"enabledCssSnippets\": [\"mine\"]}",
		"empty": "{}",
	})
	changes, err := Obsidian{}.Plan(testCtx(t, e, "gruvbox-dark"))
	if err != nil {
		t.Fatal(err)
	}
	notes := filepath.Join(e.Home, "notes/.obsidian")
	if got, want := changeAt(t, changes, notes+"/appearance.json"),
		"{\n  \"cssTheme\": \"Minimal\",\n  \"translucency\": false,\n  \"enabledCssSnippets\": [\"cloak\"]\n}"; got != want {
		t.Errorf("appearance.json:\n%s", got)
	}
	if got := changeAt(t, changes, filepath.Join(e.Home, "other/.obsidian/appearance.json")); got != `{"enabledCssSnippets": ["mine","cloak"]}` {
		t.Errorf("other vault: %s", got)
	}
	if got := changeAt(t, changes, filepath.Join(e.Home, "empty/.obsidian/appearance.json")); got != "{\n  \"enabledCssSnippets\": [\"cloak\"]\n}" {
		t.Errorf("empty vault: %q", got)
	}

	// A light theme adds its block and keeps the dark one.
	dark := changeAt(t, changes, notes+"/snippets/cloak.css")
	writeFile(t, notes+"/snippets/cloak.css", dark)
	changes, err = Obsidian{}.Plan(testCtx(t, e, "rose-pine-dawn"))
	if err != nil {
		t.Fatal(err)
	}
	both := changeAt(t, changes, notes+"/snippets/cloak.css")
	if !strings.Contains(both, "/* cloak dark: Gruvbox Dark */") || !strings.Contains(both, "body.theme-light:not(#cloak) {\n  --bg1: #FAF4ED;") {
		t.Errorf("snippet:\n%s", both)
	}
	// Applying the dark theme again changes nothing.
	writeFile(t, notes+"/snippets/cloak.css", both)
	changes, _ = Obsidian{}.Plan(testCtx(t, e, "rose-pine-dawn"))
	if again := changeAt(t, changes, notes+"/snippets/cloak.css"); again != both {
		t.Errorf("not stable:\n%s", again)
	}
}

func TestObsidianSkipsVaultsGitTracks(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	e := obsidianSetup(t, map[string]string{"repo/docs": "{}", "ignored/docs": "{}"})
	for _, repo := range []string{"repo", "ignored"} {
		if err := exec.Command("git", "init", "-q", filepath.Join(e.Home, repo)).Run(); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(e.Home, "ignored/.gitignore"), ".obsidian/\n")
	changes, err := Obsidian{}.Plan(testCtx(t, e, "nord"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range changes {
		if strings.Contains(c.Path, "/repo/") {
			t.Errorf("changed a vault git tracks: %s", c.Path)
		}
	}
	changeAt(t, changes, filepath.Join(e.Home, "ignored/docs/.obsidian/snippets/cloak.css"))
}

const scoundrelConfig = `reduced_motion = true

[theme]
background = "#000000" # mine
red = "#111111"

[theme.roles]
# What the game uses each colour for.
weapon = "orange"
card_face = "#2D2C2F"
`

func TestScoundrelKeepsRoles(t *testing.T) {
	e := &env.Env{Home: t.TempDir()}
	path := e.Config("scoundrel/config.toml")
	writeFile(t, path, scoundrelConfig)
	ctx := testCtx(t, e, "gruvbox-dark")
	changes, err := Scoundrel{}.Plan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := changeAt(t, changes, path)
	for _, want := range []string{
		"reduced_motion = true\n\n[theme]\n",
		"background = \"#282828\" # mine\nred = \"#FB4934\"\n",
		"\n\n[theme.roles]\n# What the game uses each colour for.\nweapon = \"orange\"\ncard_face = \"#2D2C2F\"\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	var v struct {
		Theme map[string]any `toml:"theme"`
	}
	if _, err := toml.Decode(got, &v); err != nil {
		t.Fatal(err)
	}
	for _, role := range theme.AllRoles() {
		if v.Theme[role] != ctx.Theme.Palette[role].Hex() {
			t.Errorf("%s = %v, want %s", role, v.Theme[role], ctx.Theme.Palette[role].Hex())
		}
	}
}

func TestScoundrelViis(t *testing.T) {
	e := &env.Env{Home: t.TempDir()}
	path := e.Config("scoundrel/config.toml")
	// [theme] missing: it goes above [theme.roles] and its comment.
	writeFile(t, path, "[theme.roles]\n# mine\nweapon = \"orange\"\n")
	changes, err := Scoundrel{}.Plan(testCtx(t, e, "viis"))
	if err != nil {
		t.Fatal(err)
	}
	got := changeAt(t, changes, path)
	for _, want := range []string{
		"[theme]\nrecessed = \"#18171A\"\nbackground = \"#1A191C\"\n",
		"foreground = \"#E2E2E3\"\nred = \"#FC808F\"\n",
		"purple = \"#B4BEFE\"\norange = \"#FFAC72\"\n",
		"light_orange = \"#FFC79E\"\n\n[theme.roles]\n# mine\nweapon = \"orange\"\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}
