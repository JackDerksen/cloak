// Package apply plans each tool's changes, then writes them with a backup
// that Undo restores.
package apply

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/aymanbagabas/go-udiff"

	"github.com/JackDerksen/cloak/internal/env"
	"github.com/JackDerksen/cloak/internal/theme"
	"github.com/JackDerksen/cloak/internal/tools"
)

const (
	keepBackups   = 20
	createdList   = ".cloak-created"
	previousTheme = ".cloak-previous"
)

type Status int

const (
	Ready Status = iota
	Skipped
	Failed
)

type Plan struct {
	Tool    tools.Tool
	Status  Status
	Changes []tools.Change
	Reason  string // why it was skipped or failed
	Reload  string
}

// Changed lists the changes that alter a file.
func (p Plan) Changed() []tools.Change {
	var out []tools.Change
	for _, c := range p.Changes {
		if !c.Noop() {
			out = append(out, c)
		}
	}
	return out
}

// Summary is "2 files", "unchanged", "skipped: ..." or "error: ...".
func (p Plan) Summary() string {
	switch p.Status {
	case Failed:
		return "error: " + p.Reason
	case Skipped:
		return "skipped: " + p.Reason
	}
	switch n := len(p.Changed()); n {
	case 0:
		return "unchanged"
	case 1:
		return "1 file"
	default:
		return fmt.Sprintf("%d files", n)
	}
}

// SelectedTools is only, if given, else the config's tools, else every
// tool set up on this machine.
func SelectedTools(e *env.Env, only []string) ([]tools.Tool, error) {
	wanted := only
	if len(wanted) == 0 {
		wanted = e.Settings.Tools
	}
	all := tools.All()
	if len(wanted) == 0 {
		var found []tools.Tool
		for _, t := range all {
			if t.Detected(e) {
				found = append(found, t)
			}
		}
		return found, nil
	}
	for _, w := range wanted {
		if !slices.Contains(tools.IDs(), w) {
			return nil, fmt.Errorf("unknown tool %q; cloak knows %s", w, strings.Join(tools.IDs(), ", "))
		}
	}
	var out []tools.Tool
	for _, t := range all {
		if slices.Contains(wanted, t.ID()) {
			out = append(out, t)
		}
	}
	return out, nil
}

func PlanAll(e *env.Env, t *theme.Theme, ts []tools.Tool) []Plan {
	ctx := tools.Ctx{Env: e, Theme: t, Remap: theme.NewRemapper(theme.Viis().Palette, t.Palette)}
	plans := make([]Plan, len(ts))
	for i, tool := range ts {
		p := Plan{Tool: tool, Reload: tool.Reload(ctx)}
		if why := tool.Unavailable(e); why != "" {
			p.Status, p.Reason = Skipped, why
		} else if changes, err := tool.Plan(ctx); err != nil {
			p.Status, p.Reason = Failed, err.Error()
		} else {
			p.Changes = changes
		}
		plans[i] = p
	}
	return plans
}

// Commit writes every planned change after saving the files it replaces.
// It returns the backup folder, or "" if nothing needed writing.
func Commit(e *env.Env, t *theme.Theme, plans []Plan) (string, error) {
	// Several tools may write one shared file; write it once.
	var changes []tools.Change
	seen := map[string]bool{}
	for _, p := range plans {
		for _, c := range p.Changed() {
			if !seen[c.Path] {
				seen[c.Path] = true
				changes = append(changes, c)
			}
		}
	}
	if len(changes) == 0 {
		return "", recordCurrent(e, t.Slug)
	}

	dir := e.State("backups/" + time.Now().UTC().Format("2006-01-02_150405.000"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	// The created list holds the files apply makes and, ending in /, the
	// folders it makes for them, deepest first, so undo can remove both.
	var created strings.Builder
	madeDir := map[string]bool{}
	for _, c := range changes {
		if c.Before == nil {
			created.WriteString(c.Path + "\n")
			for d := filepath.Dir(c.Path); !madeDir[d] && !exists(d); d = filepath.Dir(d) {
				madeDir[d] = true
				created.WriteString(d + "/\n")
			}
			continue
		}
		saved := filepath.Join(dir, relative(e, c.Path))
		if err := os.MkdirAll(filepath.Dir(saved), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(saved, []byte(*c.Before), 0o644); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, createdList), []byte(created.String()), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, previousTheme), []byte(Current(e)), 0o644); err != nil {
		return "", err
	}
	for _, c := range changes {
		if err := writeAtomic(c.Path, c.After); err != nil {
			return dir, err
		}
	}
	if err := recordCurrent(e, t.Slug); err != nil {
		return dir, err
	}
	return dir, prune(e)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Undo restores the most recent backup and removes it.
func Undo(e *env.Env) ([]string, error) {
	dirs := backups(e)
	if len(dirs) == 0 {
		return nil, errors.New("there is nothing to undo")
	}
	dir := dirs[len(dirs)-1]
	var done []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == createdList || d.Name() == previousTheme {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		target := filepath.Join(e.Home, rel)
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := writeAtomic(target, string(text)); err != nil {
			return err
		}
		done = append(done, "restored "+e.Show(target))
		return nil
	})
	if err != nil {
		return done, err
	}
	if list, err := os.ReadFile(filepath.Join(dir, createdList)); err == nil {
		var dirs []string
		for _, path := range strings.Split(string(list), "\n") {
			if path == "" {
				continue
			}
			if strings.HasSuffix(path, "/") {
				dirs = append(dirs, strings.TrimSuffix(path, "/"))
			} else if err := os.Remove(path); err == nil {
				done = append(done, "removed "+e.Show(path))
			}
		}
		// Deepest first; a folder that holds anything else stays.
		sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
		for _, d := range dirs {
			_ = os.Remove(d)
		}
	}
	previous, _ := os.ReadFile(filepath.Join(dir, previousTheme))
	if err := recordCurrent(e, strings.TrimSpace(string(previous))); err != nil {
		return done, err
	}
	return done, os.RemoveAll(dir)
}

// Current is the slug of the theme cloak last applied, or "".
func Current(e *env.Env) string {
	b, _ := os.ReadFile(e.State("current"))
	return strings.TrimSpace(string(b))
}

func recordCurrent(e *env.Env, slug string) error {
	path := e.State("current")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(slug+"\n"), 0o644)
}

// writeAtomic replaces a file in one step. A symlinked config (from a
// dotfiles repo, say) is written through to its target, so the link survives.
func writeAtomic(path, text string) error {
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	tmp := filepath.Join(filepath.Dir(target), "."+filepath.Base(target)+".cloak-tmp")
	if err := os.WriteFile(tmp, []byte(text), mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

func relative(e *env.Env, path string) string {
	if rel, err := filepath.Rel(e.Home, path); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return strings.TrimPrefix(path, "/")
}

func backups(e *env.Env) []string {
	entries, _ := os.ReadDir(e.State("backups"))
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, e.State("backups/"+entry.Name()))
		}
	}
	sort.Strings(dirs)
	return dirs
}

func prune(e *env.Env) error {
	dirs := backups(e)
	for len(dirs) > keepBackups {
		if err := os.RemoveAll(dirs[0]); err != nil {
			return err
		}
		dirs = dirs[1:]
	}
	return nil
}

// PrintDiff writes a unified diff of every planned change.
func PrintDiff(w io.Writer, e *env.Env, plans []Plan, color bool) {
	paint := func(code, s string) string {
		if !color {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	seen := map[string]bool{}
	for _, p := range plans {
		if p.Status != Ready {
			fmt.Fprintln(w, paint("1", p.Tool.Title()+": "+p.Summary()))
			continue
		}
		for _, c := range p.Changed() {
			if seen[c.Path] {
				continue
			}
			seen[c.Path] = true
			label := ""
			before := ""
			if c.Before == nil {
				label = " (new file)"
			} else {
				before = *c.Before
			}
			fmt.Fprintln(w, paint("1", p.Tool.Title()+": "+e.Show(c.Path)+label))
			diff := udiff.Unified("before", "after", before, c.After)
			for _, line := range strings.Split(strings.TrimRight(diff, "\n"), "\n") {
				switch {
				case strings.HasPrefix(line, "---") || strings.HasPrefix(line, "+++"):
					continue
				case strings.HasPrefix(line, "-"):
					line = paint("31", line)
				case strings.HasPrefix(line, "+"):
					line = paint("36", line)
				case strings.HasPrefix(line, "@@"):
					line = paint("2", line)
				}
				fmt.Fprintln(w, line)
			}
			fmt.Fprintln(w)
		}
	}
}
