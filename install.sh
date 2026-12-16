#!/bin/sh
# install.sh -- links every file of each package into $HOME (stow layout,
# without needing stow). Files are linked one by one, so app dirs such as
# ~/.config/kitty stay real dirs and can hold local, untracked files.
#
#   ./install.sh            link all packages
#   ./install.sh sway nvim  link only those
#   ./install.sh tools      build the Go tools into ~/.local/bin
#
# An existing file that is not already our link is moved to
# ~/.local/state/dotfiles-backup/<date>/ before linking, never overwritten.
set -eu

repo=$(cd "$(dirname "$0")" && pwd)
packages="sway kitty waybar wofi nvim zsh tmux gdb systemd backup"
backup="$HOME/.local/state/dotfiles-backup/$(date +%Y%m%d-%H%M%S)"

link_package() {
    pkg=$1
    [ -d "$repo/$pkg" ] || { echo "no such package: $pkg" >&2; exit 1; }
    (cd "$repo/$pkg" && find . -type f) | while read -r rel; do
        rel=${rel#./}
        src="$repo/$pkg/$rel"
        dst="$HOME/$rel"
        if [ -L "$dst" ] && [ "$(readlink "$dst")" = "$src" ]; then
            continue
        fi
        if [ -e "$dst" ] || [ -L "$dst" ]; then
            mkdir -p "$backup/$(dirname "$rel")"
            mv "$dst" "$backup/$rel"
            echo "backed up ~/$rel"
        fi
        mkdir -p "$(dirname "$dst")"
        ln -s "$src" "$dst"
        echo "linked ~/$rel"
    done
}

build_tools() {
    mkdir -p "$HOME/.local/bin"
    for dir in "$repo"/tools/*/; do
        name=$(basename "$dir")
        if [ -f "$dir/go.mod" ]; then
            (cd "$dir" && go build -o "$HOME/.local/bin/$name" .)
        else
            (cd "$dir" && go build -o "$HOME/.local/bin/$name" main.go)
        fi
        echo "built ~/.local/bin/$name"
    done
}

if [ "${1:-}" = tools ]; then
    build_tools
    exit 0
fi

for pkg in ${*:-$packages}; do
    link_package "$pkg"
done

if command -v systemctl >/dev/null 2>&1; then
    systemctl --user daemon-reload 2>/dev/null || true
fi
