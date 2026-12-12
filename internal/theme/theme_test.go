package theme

import "testing"

func TestParseColor(t *testing.T) {
	want := Color{0x1A, 0x19, 0x1C}
	for _, s := range []string{"#1A191C", "1a191c", "0x1A191C"} {
		if c, ok := ParseColor(s); !ok || c != want {
			t.Errorf("ParseColor(%q) = %v, %v", s, c, ok)
		}
	}
	if c, _ := ParseColor("#fff"); c != White {
		t.Errorf("#fff = %v", c)
	}
	if _, ok := ParseColor("#12345"); ok {
		t.Error("#12345 parsed")
	}
}

func TestOklabRoundTrip(t *testing.T) {
	for _, s := range []string{"#1A191C", "#E2E2E3", "#B4BEFE", "#FC808F", "#000000", "#FFFFFF"} {
		c, _ := ParseColor(s)
		if got := fromOklab(c.oklab()); got != c {
			t.Errorf("%s round-trips to %s", s, got)
		}
	}
}

func TestMapHexInText(t *testing.T) {
	in := "# heading\na = \"#e2e2e3ff\"\nb = \"#B4BEFE\" # note\nc = \"#12345\""
	got := MapHexInText(in, func(Color) Color { return Black })
	want := "# heading\na = \"#000000ff\"\nb = \"#000000\" # note\nc = \"#12345\""
	if got != want {
		t.Errorf("got %q", got)
	}
}

func builtinTheme(t *testing.T, slug string) *Theme {
	t.Helper()
	text, err := builtin.ReadFile("themes/" + slug + ".toml")
	if err != nil {
		t.Fatal(err)
	}
	th, err := Parse(slug, string(text), "", Viis())
	if err != nil {
		t.Fatal(err)
	}
	return th
}

func TestBuiltinsParse(t *testing.T) {
	themes, errs := LoadAll(t.TempDir())
	if len(errs) > 0 || len(themes) != 45 || themes[0].Slug != "viis" {
		t.Fatalf("themes %d, errors %v", len(themes), errs)
	}
}

func TestMinimalThemeDerivesTheRest(t *testing.T) {
	text := `
[palette]
background = "#101010"
foreground = "#F0F0F0"
dark_gray = "#303030"
mid_gray = "#404040"
light_gray = "#707070"
red = "#FF0000"
green = "#00FF00"
yellow = "#FFFF00"
blue = "#0000FF"
purple = "#FF00FF"
orange = "#FF8000"
`
	th, err := Parse("x", text, "", Viis())
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range AllRoles() {
		if _, ok := th.Palette[k]; !ok {
			t.Errorf("missing %s", k)
		}
	}
}

func TestIdentityIsExact(t *testing.T) {
	v := Viis()
	c, _ := ParseColor("#5E5C66")
	if got := NewRemapper(v.Palette, v.Palette).Map(c); got != c {
		t.Errorf("got %s", got)
	}
}

func TestRolesMapToRoles(t *testing.T) {
	v, g := Viis(), builtinTheme(t, "gruvbox-dark")
	r := NewRemapper(v.Palette, g.Palette)
	for _, k := range []string{"background", "purple", "light_gray"} {
		if got := r.Map(v.Palette[k]); got != g.Palette[k] {
			t.Errorf("%s: got %s, want %s", k, got, g.Palette[k])
		}
	}
}

func TestGreysBetweenRolesStayBetween(t *testing.T) {
	v, rose := Viis(), builtinTheme(t, "rose-pine-dawn")
	r := NewRemapper(v.Palette, rose.Palette)
	// #54515A sits between viis mid and light grey.
	c, _ := ParseColor("#54515A")
	l := r.Map(c).Lightness()
	mid, light := rose.Palette["mid_gray"].Lightness(), rose.Palette["light_gray"].Lightness()
	if !(l < mid && l > light) {
		t.Errorf("%f not between %f and %f", l, light, mid)
	}
}
