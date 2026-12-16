# dotfiles

Fedora + sway, text-only and monochrome ("phosphor"): sway, waybar, wofi,
kitty, neovim, zsh, tmux and gdb, plus a handful of small Go tools that glue
the desktop together.

## Layout

Each top-level directory is a package laid out as it goes under `$HOME`
(the GNU stow convention):

| Package   | Installs |
|-----------|----------|
| `sway`    | `~/.config/sway/` |
| `waybar`  | `~/.config/waybar/` |
| `wofi`    | `~/.config/wofi/` |
| `kitty`   | `~/.config/kitty/` (config + phosphor theme) |
| `nvim`    | `~/.config/nvim/` (lazy.nvim, LSP, `reviewed.lua`) |
| `zsh`     | `~/.zshrc`, `~/.zshenv` |
| `tmux`    | `~/.tmux.conf` |
| `gdb`     | `~/.gdbinit` |
| `systemd` | user units: backup every 14 days |
| `backup`  | `~/scripts/backup.sh` (rsync to an external disk) |

`tools/` holds the Go tools the sway config calls (`~/.local/bin/<name>`);
each file's header says what it does:

| Tool | Does |
|------|------|
| `clip` | clipboard history (skips password manager copies) |
| `dropterm` | quake-style drop-down kitty |
| `fullfeed` | newsboat filter that inlines full article text |
| `keyring-nopass` | drops the gnome-keyring login password prompt |
| `keys` | cheat sheet of the live sway bindings |
| `min` | minimize / restore windows through the scratchpad |
| `proj` | fuzzy jump to a project in `~/Docs/dev` |
| `qlog` | decodes QEMU AArch64 exception logs and ESR values |
| `swaystatus` | text status line for swaybar |
| `sys` | minimal system fetch |
| `vol` | volume of the sink that is actually playing |
| `wall` | wallpaper switcher for both monitors |
| `ws` | 10 workspaces per monitor |

`wallpapers/gen.py` generates the phosphor wallpapers.

## Install

```bash
git clone https://github.com/mixx86/dotfiles ~/Docs/dev/dotfiles
cd ~/Docs/dev/dotfiles
./install.sh          # link every package into $HOME
./install.sh tools    # build the Go tools into ~/.local/bin
```

Files are symlinked one by one, so editing `~/.config/sway/config` edits the
repo. Anything already in place is moved to
`~/.local/state/dotfiles-backup/<date>/` first.

## License

[Apache License 2.0](LICENSE).
