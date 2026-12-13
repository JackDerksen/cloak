# cloak

Switch the colour theme of all my tools at once, from one picker or one command.

This is a vibe-coded tool built mainly for my own setup. It knows about the tools I use
(Redox, lx, Pomo, Scoundrel, Carbon, Zed, Ghostty, btop, Starship, fzf, skim, gowall,
Codex and Obsidian), on macOS, and it treats my own hand-tuned viis theme in each of
them as the template for every other theme. Feel free to use it or borrow ideas, but
expect it to assume things about your machine.

<img width="3024" height="1898" alt="CleanShot 2026-12-12 at 7 44 46 PM@2x" src="https://github.com/user-attachments/assets/2bdbbcee-e826-4fb4-9259-0689a230a6c9" />

```sh
cloak                      # picker with a live preview
cloak apply gruvbox-dark   # apply from the shell
cloak apply viis -n        # dry run: show the diff, write nothing
cloak apply nord --only zed,lx
cloak undo                 # put back what the last apply changed
cloak list | current | tools
cloak new forest --from gruvbox-dark   # start your own theme
```

## Install

```sh
go install github.com/JackDerksen/cloak@latest
```

Starship, fzf and skim find their colours through the environment, so source this from
your shell's startup file once:

```sh
source ~/.config/cloak/env.sh
```

## How it works

Each tool's viis config is the template. cloak translates every viis colour onto the
target theme: exact palette roles map to the target's roles, greys keep their place on
the neutral ramp, and other hues keep their offset from the nearest accent. Applying
viis gives back the originals exactly. When a tool already ships a theme (Zed's One Dark,
btop's Nord, and so on), cloak selects that one instead of generating it.

cloak only touches the theme settings in each config, keeping comments and formatting.
It backs up every file it changes to `~/.local/state/cloak/backups/`, so `cloak undo`
can put them back.

About 45 themes are built in: Catppuccin, Dracula, Everforest, GitHub, Gruvbox, Kanagawa,
Material, Mono, Monokai Pro, Nord, One, Oxocarbon, Rosé Pine, Solarized, Tokyo Night,
Vague, VS Code, and their variants. Add your own in `~/.config/cloak/themes/<name>.toml`;
`cloak new` writes a starting point.

To limit which tools cloak touches, list them in `~/.config/cloak/config.toml`:

```toml
tools = ["zed", "ghostty", "btop"]
```

## Notes

- btop saves its settings when it quits, so quit it before applying.
- Every command honours `$HOME`, so `HOME=/tmp/sandbox cloak apply ...` tries a theme
  against copies of your configs.
- To add a tool, implement `Tool` in `internal/tools/` and list it in `tools.All()`.
