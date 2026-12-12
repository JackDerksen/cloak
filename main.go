// Command cloak switches the theme of every tool at once.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/JackDerksen/cloak/internal/apply"
	"github.com/JackDerksen/cloak/internal/env"
	"github.com/JackDerksen/cloak/internal/theme"
	"github.com/JackDerksen/cloak/internal/tools"
	"github.com/JackDerksen/cloak/internal/tui"
)

const usage = `cloak switches the theme of every tool at once.

Usage:
  cloak                          pick a theme, with a preview
  cloak apply [theme]            apply a theme (default: reapply the current one)
      -n, --dry-run              print the changes as a diff, write nothing
      --only redox,zed           only these tools
  cloak undo                     restore the files the last apply changed
  cloak list                     list themes
  cloak current                  print the theme cloak last applied
  cloak tools                    show which tools cloak found
  cloak new <name> [--from viis] start a theme in ~/.config/cloak/themes
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "cloak:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	e, err := env.Load()
	if err != nil {
		return err
	}
	themes, errs := theme.LoadAll(e.ConfigHome())
	for _, err := range errs {
		fmt.Fprintln(os.Stderr, "cloak: skipping a theme:", err)
	}

	if len(args) == 0 {
		if !term.IsTerminal(os.Stdout.Fd()) {
			return errors.New("the picker needs a terminal; try `cloak list` or `cloak apply <theme>`")
		}
		return tui.Run(e, themes)
	}

	command, args := args[0], args[1:]
	switch command {
	case "apply":
		return applyCommand(e, themes, args)
	case "undo":
		lines, err := apply.Undo(e)
		for _, l := range lines {
			fmt.Println(l)
		}
		return err
	case "list":
		current := apply.Current(e)
		for _, t := range themes {
			mark, origin := " ", ""
			if t.Slug == current {
				mark = "*"
			}
			if !t.Builtin() {
				origin = "  " + e.Show(t.Path)
			}
			fmt.Printf("%s %-20s %-20s %s%s\n", mark, t.Slug, t.Name, t.Appearance(), origin)
		}
		return nil
	case "current":
		if c := apply.Current(e); c != "" {
			fmt.Println(c)
		} else {
			fmt.Println("(none applied yet)")
		}
		return nil
	case "tools":
		selected, err := apply.SelectedTools(e, nil)
		if err != nil {
			return err
		}
		width := 0
		for _, t := range tools.All() {
			width = max(width, len(e.Show(t.Marker(e))))
		}
		for _, t := range tools.All() {
			state := "not found"
			switch {
			case contains(selected, t):
				state = "on"
				if why := t.Unavailable(e); why != "" {
					state = "skipped: " + why
				}
			case t.Detected(e):
				state = "off (not in config tools)"
			}
			fmt.Printf("%-9s %-*s  %s\n", t.ID(), width, e.Show(t.Marker(e)), state)
		}
		return nil
	case "new":
		return newCommand(e, themes, args)
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	}
	return fmt.Errorf("unknown command %q\n\n%s", command, usage)
}

func applyCommand(e *env.Env, themes []*theme.Theme, args []string) error {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	var dryRun bool
	var only string
	fs.BoolVar(&dryRun, "n", false, "")
	fs.BoolVar(&dryRun, "dry-run", false, "")
	fs.StringVar(&only, "only", "", "")
	positional, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	name := apply.Current(e)
	if len(positional) > 0 {
		name = positional[0]
	}
	if name == "" {
		return errors.New("which theme? see `cloak list`")
	}
	t, err := theme.Find(themes, name)
	if err != nil {
		return err
	}
	var onlyList []string
	if only != "" {
		onlyList = strings.Split(only, ",")
	}
	selected, err := apply.SelectedTools(e, onlyList)
	if err != nil {
		return err
	}
	plans := apply.PlanAll(e, t, selected)

	if dryRun {
		color := term.IsTerminal(os.Stdout.Fd()) && os.Getenv("NO_COLOR") == ""
		apply.PrintDiff(os.Stdout, e, plans, color)
		for _, p := range plans {
			fmt.Printf("%-9s %s\n", p.Tool.Title(), p.Summary())
		}
		return nil
	}

	backup, err := apply.Commit(e, t, plans)
	if err != nil {
		return err
	}
	fmt.Println("Applied", t.Name)
	failed := false
	for _, p := range plans {
		hint := ""
		if len(p.Changed()) > 0 {
			hint = p.Reload
		}
		failed = failed || p.Status == apply.Failed
		fmt.Printf("  %-9s %-12s %s\n", p.Tool.Title(), p.Summary(), hint)
	}
	if backup != "" {
		fmt.Printf("Backup in %s (cloak undo restores it)\n", e.Show(backup))
	}
	if failed {
		return errors.New("some tools were not themed")
	}
	return nil
}

func newCommand(e *env.Env, themes []*theme.Theme, args []string) error {
	fs := flag.NewFlagSet("new", flag.ContinueOnError)
	from := fs.String("from", "viis", "")
	positional, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(positional) != 1 {
		return errors.New("usage: cloak new <name> [--from theme]")
	}
	name := positional[0]
	source, err := theme.Find(themes, *from)
	if err != nil {
		return err
	}
	dir := theme.UserDir(e.ConfigHome())
	path := filepath.Join(dir, name+".toml")
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", e.Show(path))
	}
	// A copy is a new theme: drop the header, the native picks and the name.
	text := source.Source()
	if i := strings.Index(text, "\n[native]"); i >= 0 {
		text = text[:i+1]
	} else if i := strings.Index(text, "\n# Carbon"); i >= 0 {
		text = text[:i+1]
	}
	var body []string
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		if len(body) == 0 && strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "name = ") {
			line = fmt.Sprintf("name = %q", name)
		}
		body = append(body, line)
	}
	header := fmt.Sprintf("# %s, started from %s. Omitted roles (surface, selection, context,\n"+
		"# recessed, light_*) are derived; see README.md.\n", name, source.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(header+strings.Join(body, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Println("Created", e.Show(path))
	return nil
}

// parseInterspersed allows flags before and after positional arguments.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(new(strings.Builder))
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return positional, nil
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func contains(list []tools.Tool, t tools.Tool) bool {
	for _, l := range list {
		if l.ID() == t.ID() {
			return true
		}
	}
	return false
}
