package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JackDerksen/cloak/internal/env"
	"github.com/JackDerksen/cloak/internal/theme"
)

// A theme Carbon does not ship, so cloak generates one.
const forestTheme = `name = "Forest"
appearance = "dark"

[palette]
background = "#1F2A24"
foreground = "#E2E2E3"
dark_gray = "#333137"
mid_gray = "#413E46"
light_gray = "#68656F"
red = "#FC808F"
green = "#BCF092"
yellow = "#FFDA84"
blue = "#9BE3ED"
purple = "#B4BEFE"
orange = "#FFAC72"
`

// fakeCarbon installs a Carbon build in home that carries these themes.
func fakeCarbon(t *testing.T, home string, themes ...string) {
	t.Helper()
	dir := filepath.Join(home, "Applications/Carbon.app/Contents/MacOS")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	binary := "ui-accent-2"
	for _, name := range themes {
		binary += "\x00themes/" + name + ".toml"
	}
	if err := os.WriteFile(filepath.Join(dir, "Carbon"), []byte(binary), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestMain(m *testing.M) {
	// Look only at Carbon builds the tests install.
	systemApplications = os.DevNull
	os.Exit(m.Run())
}

func carbonPlan(t *testing.T, config *string, slug string, carbonThemes ...string) (string, []Change) {
	t.Helper()
	e := &env.Env{Home: t.TempDir()}
	if carbonThemes != nil {
		fakeCarbon(t, e.Home, carbonThemes...)
	}
	path := e.Config("carbon/config.toml")
	if config != nil {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(*config), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var th *theme.Theme
	if slug == "forest" {
		var err error
		if th, err = theme.Parse("forest", forestTheme, "", theme.Viis()); err != nil {
			t.Fatal(err)
		}
	} else {
		themes, _ := theme.LoadAll(e.ConfigHome())
		var err error
		if th, err = theme.Find(themes, slug); err != nil {
			t.Fatal(err)
		}
	}
	ctx := Ctx{Env: e, Theme: th, Remap: theme.NewRemapper(theme.Viis().Palette, th.Palette)}
	changes, err := Carbon{}.Plan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range changes {
		if c.Path == path {
			return c.After, changes
		}
	}
	return deref(config), changes
}

func ptr(s string) *string { return &s }

func TestCarbonPairChangesOneHalf(t *testing.T) {
	pair := ptr("theme = \"light:Mono Light,dark:viis\"   # one theme, or one for each system appearance\nfont-size = 21\n")
	cases := []struct{ slug, want string }{
		{"nord", `theme = "light:Mono Light,dark:Nord"   # one theme, or one for each system appearance`},
		{"rose-pine-dawn", `theme = "light:Rose Pine Dawn,dark:viis"   # one theme, or one for each system appearance`},
		{"forest", `theme = "light:Mono Light,dark:cloak-dark"   # one theme, or one for each system appearance`},
	}
	for _, c := range cases {
		got, _ := carbonPlan(t, pair, c.slug)
		if first := strings.SplitN(got, "\n", 2)[0]; first != c.want {
			t.Errorf("%s: got %q, want %q", c.slug, first, c.want)
		}
		if !strings.Contains(got, "font-size = 21") {
			t.Errorf("%s: lost the rest of the file:\n%s", c.slug, got)
		}
	}
	// The half already showing the theme: nothing to do.
	if got, _ := carbonPlan(t, pair, "viis"); got != *pair {
		t.Errorf("viis on a pair with dark:viis changed it: %q", got)
	}
}

func TestCarbonPairCollapses(t *testing.T) {
	// Both halves the same theme: Carbon writes it as one name, and for
	// the default, none.
	got, _ := carbonPlan(t, ptr("theme = \"light:viis,dark:Nord\"\nfont-size = 21\n"), "viis")
	if got != "font-size = 21\n" {
		t.Errorf("got %q", got)
	}
	got, _ = carbonPlan(t, ptr("theme = \"light:Nord,dark:viis\"\n"), "nord")
	if got != "theme = \"Nord\"\n" {
		t.Errorf("got %q", got)
	}
}

func TestCarbonPairKeepsMatchingHalf(t *testing.T) {
	got, _ := carbonPlan(t, ptr("theme = \"light:viis,dark:Nord\"\n"), "nord")
	if got != "theme = \"light:viis,dark:Nord\"\n" {
		t.Errorf("dark theme on dark:Nord changed the pair: %q", got)
	}
	got, _ = carbonPlan(t, ptr("theme = \"light:Mono Light,dark:Nord\"\n"), "mono-light")
	if got != "theme = \"light:Mono Light,dark:Nord\"\n" {
		t.Errorf("got %q", got)
	}
	got, _ = carbonPlan(t, ptr("theme = \"light:Gruvbox Light,dark:Gruvbox Dark\"\n"), "everforest-dark")
	if got != "theme = \"light:Gruvbox Light,dark:Everforest Dark\"\n" {
		t.Errorf("got %q", got)
	}
}

func TestCarbonSingleTheme(t *testing.T) {
	got, _ := carbonPlan(t, ptr("theme = \"Nord\"\nfont-size = 21\n"), "dracula")
	if got != "theme = \"Dracula\"\nfont-size = 21\n" {
		t.Errorf("got %q", got)
	}
	// Back to the default: the key goes, as if never set...
	got, _ = carbonPlan(t, ptr("theme = \"Nord\"\nfont-size = 21\n"), "viis")
	if got != "font-size = 21\n" {
		t.Errorf("got %q", got)
	}
	// ...unless it carries a comment.
	got, _ = carbonPlan(t, ptr("theme = \"Nord\" # mine\n"), "viis")
	if got != "theme = \"viis\" # mine\n" {
		t.Errorf("got %q", got)
	}
	// A generated theme for a single choice keeps the plain name.
	got, changes := carbonPlan(t, ptr("theme = \"Nord\"\n"), "forest")
	if got != "theme = \"cloak\"\n" || !strings.HasSuffix(changes[len(changes)-1].Path, "carbon/themes/cloak.toml") {
		t.Errorf("got %q, files %v", got, changes)
	}
	// No config and the default theme: no file is created.
	if _, changes := carbonPlan(t, nil, "viis"); len(changes) != 0 {
		t.Errorf("viis with no config made %v", changes)
	}
}

func TestParseCarbonChoice(t *testing.T) {
	cases := map[string]carbonChoice{
		"Nord":                         {"Nord", "Nord"},
		" dark:Nord , light:One Light": {"One Light", "Nord"},
		"light:Nord":                   {"light:Nord", "light:Nord"}, // Carbon rejects it
		"light:,dark:Nord":             {"light:,dark:Nord", "light:,dark:Nord"},
	}
	for in, want := range cases {
		if got := parseCarbonChoice(in); got != want {
			t.Errorf("%q: got %+v, want %+v", in, got, want)
		}
	}
}

func TestCarbonGeneratesThemesItLacks(t *testing.T) {
	config := ptr("theme = \"Nord\"\n")
	// The installed build carries Nord but not Monokai Pro yet.
	got, changes := carbonPlan(t, config, "monokai-pro", "Nord", "Dracula")
	if got != "theme = \"cloak\"\n" || !strings.HasSuffix(changes[len(changes)-1].Path, "carbon/themes/cloak.toml") {
		t.Errorf("got %q, files %v", got, changes)
	}
	if got, _ := carbonPlan(t, config, "dracula", "Nord", "Dracula"); got != "theme = \"Dracula\"\n" {
		t.Errorf("got %q", got)
	}
	// A build that has it: chosen by name.
	if got, _ := carbonPlan(t, config, "monokai-pro", "Monokai Pro"); got != "theme = \"Monokai Pro\"\n" {
		t.Errorf("got %q", got)
	}
	// No build to look at: the name is trusted.
	if got, _ := carbonPlan(t, config, "monokai-pro"); got != "theme = \"Monokai Pro\"\n" {
		t.Errorf("got %q", got)
	}
}
