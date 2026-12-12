package tools

import (
	"strings"
	"testing"
)

func TestSetZedThemeObjectForm(t *testing.T) {
	s := "// c\n{\n  \"a\": [1, {\"theme\": 2}], /* x */\n  \"theme\": {\n    \"mode\": \"dark\",\n    \"light\": \"One Light\",\n    \"dark\": \"viis\",\n  },\n}\n"
	got, err := setZedTheme(s, "Cloak", "light")
	must(t, err)
	want := strings.NewReplacer(`"One Light"`, `"Cloak"`, `"mode": "dark"`, `"mode": "light"`).Replace(s)
	if got != want {
		t.Errorf("got\n%s", got)
	}
}

func TestSetZedThemeStringAndMissing(t *testing.T) {
	if got, _ := setZedTheme(`{"theme": "x"}`, "y", "dark"); got != `{"theme": "y"}` {
		t.Errorf("got %s", got)
	}
	if got, _ := setZedTheme(`{}`, "y", "dark"); got != "{\n    \"theme\": \"y\",}" {
		t.Errorf("got %s", got)
	}
}

func TestSetJSONMember(t *testing.T) {
	got, err := setJSONMember(`{"name": "viis", "x": {"name": 1}}`, "name", `"Cloak"`)
	must(t, err)
	if got != `{"name": "Cloak", "x": {"name": 1}}` {
		t.Errorf("got %s", got)
	}
	got, _ = setJSONMember(`{"x": 1}`, "y", `2`)
	if got != `{"y": 2,"x": 1}` {
		t.Errorf("got %s", got)
	}
}
