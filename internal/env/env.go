// Package env says where configs live. Everything hangs off $HOME, so
// `HOME=/somewhere cloak ...` tries cloak against copies of your configs.
package env

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type Env struct {
	Home     string
	Settings Settings
}

// Settings is ~/.config/cloak/config.toml, all optional.
type Settings struct {
	// Tools to theme; default is every tool cloak finds.
	Tools []string `toml:"tools"`
	Zed   struct {
		// The viis theme JSON that generated Zed themes are recoloured from.
		Template string `toml:"template"`
	} `toml:"zed"`
}

func Load() (*Env, error) {
	home := os.Getenv("HOME")
	if home == "" {
		return nil, errors.New("HOME is not set")
	}
	e := &Env{Home: home}
	path := e.Config("cloak/config.toml")
	if text, err := os.ReadFile(path); err == nil {
		meta, err := toml.Decode(string(text), &e.Settings)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Show(path), err)
		}
		if undecoded := meta.Undecoded(); len(undecoded) > 0 {
			return nil, fmt.Errorf("%s: unknown setting %q", e.Show(path), undecoded[0].String())
		}
	}
	return e, nil
}

func (e *Env) ConfigHome() string { return filepath.Join(e.Home, ".config") }

func (e *Env) Config(rel string) string { return filepath.Join(e.ConfigHome(), rel) }

func (e *Env) State(rel string) string {
	return filepath.Join(e.Home, ".local", "state", "cloak", rel)
}

// Expand turns a leading ~/ into $HOME.
func (e *Env) Expand(path string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return filepath.Join(e.Home, rest)
	}
	return path
}

// Show shortens a path under $HOME to ~/... for display.
func (e *Env) Show(path string) string {
	if rel, err := filepath.Rel(e.Home, path); err == nil && !strings.HasPrefix(rel, "..") {
		return "~/" + rel
	}
	return path
}
