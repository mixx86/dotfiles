# ~/.zshrc -- minimal. original en ~/Docs/dev/dotfiles/backup-2026-11-13/zshrc

# --- oh-my-zsh (solo por el plugin git) -----------------------------------
export ZSH="$HOME/.oh-my-zsh"
ZSH_THEME=""
DISABLE_AUTO_TITLE="true"
plugins=(git)
source $ZSH/oh-my-zsh.sh

# --- historial --------------------------------------------------------------
HISTFILE=~/.zsh_history
HISTSIZE=100000
SAVEHIST=100000
setopt hist_ignore_all_dups hist_ignore_space share_history extended_history

# --- prompt: ~/Docs/dev/xen/xen-new-vgic main $ ---------------------------------------
# sin powerline, sin glifos. host solo por ssh. '$' en rojo si el ultimo comando fallo.
autoload -Uz vcs_info add-zsh-hook
zstyle ':vcs_info:*' enable git
zstyle ':vcs_info:git:*' check-for-changes true
zstyle ':vcs_info:git:*' unstagedstr '*'
zstyle ':vcs_info:git:*' stagedstr '+'
zstyle ':vcs_info:git:*' formats       ' %F{#707070}%b%u%c%f'
zstyle ':vcs_info:git:*' actionformats ' %F{#707070}%b%u%c%f %F{#d0a070}%a%f'
add-zsh-hook precmd vcs_info
setopt prompt_subst

_host=''
[[ -n $SSH_TTY ]] && _host='%F{#505050}%n@%m%f '
PROMPT='${_host}%F{#d0d0d0}%~%f${vcs_info_msg_0_} %(?.%F{#505050}.%F{#d07070})$%f '
RPROMPT='%(?..%F{#d07070}%?%f)'

# --- colores de herramientas a juego con phosphor --------------------------
export BAT_THEME="ansi"
export MANPAGER="nvim +Man!"
export LESS="-R"
export FZF_DEFAULT_COMMAND='fd --type f --hidden --exclude .git'
export FZF_DEFAULT_OPTS="--height=40% --layout=reverse --border=sharp --info=inline-right \
  --prompt='> ' --pointer='>' --marker='*' --no-scrollbar \
  --color=bg:-1,bg+:#303030,fg:#707070,fg+:#d0d0d0,hl:#d0a070,hl+:#d0a070 \
  --color=border:#303030,prompt:#d0d0d0,pointer:#d0d0d0,marker:#a8c080,info:#505050,spinner:#505050,header:#505050"
export FZF_CTRL_T_COMMAND="$FZF_DEFAULT_COMMAND"
source <(fzf --zsh)

# --- aliases ----------------------------------------------------------------
alias cat='bat --style=plain --paging=never'
alias ls='ls --color=auto --group-directories-first -h'
alias ll='ls -l'
alias la='ls -lA'
alias dev='cd ~/Docs/dev'
alias vi='nvim'
alias vim='nvim'
alias copy='wl-copy'
alias paste='wl-paste'
alias ip='ip -c'
alias mkart='~/Docs/dev/dotfiles/zsh/mkart.sh'
alias mktools='~/Docs/dev/dotfiles/zsh/mktools.sh'

# zoxide si esta instalado (z <trozo-de-ruta>)
(( $+commands[zoxide] )) && eval "$(zoxide init zsh)"
# direnv si esta instalado (toolchains por proyecto con .envrc)
(( $+commands[direnv] )) && eval "$(direnv hook zsh)"

# Ctrl+F: saltar a un proyecto de ~/Docs/dev con fzf
_proj_widget() {
    local p
    p=$(proj | fzf --prompt='proj> ' --preview='git -C ~/Docs/dev/{} log --oneline -8 2>/dev/null || ls ~/Docs/dev/{}' --preview-window=right,50%,border-left)
    [[ -n $p ]] && cd ~/Docs/dev/$p
    vcs_info
    zle reset-prompt
}
zle -N _proj_widget
bindkey '^F' _proj_widget

# aviso cuando termina un comando largo (>30 s): notificacion + bell
# (el bell hace que kitty marque la ventana como urgente y sway pinte el workspace en rojo)
_long_cmd_ignore=(nvim vim vi less man ssh htop btop newsboat aerc ranger lazygit wiremix nmtui gdb tmux top watch tail journalctl fzf)
_notify_preexec() { _cmd_start=$EPOCHSECONDS; _cmd_line=$1 }
_notify_precmd() {
    local rc=$? dt
    [[ -n $_cmd_start ]] || return
    dt=$(( EPOCHSECONDS - _cmd_start )); unset _cmd_start
    (( dt >= 30 )) || return
    local -a w=(${(z)_cmd_line})
    (( ${_long_cmd_ignore[(Ie)$w[1]]} )) && return
    # git log/diff/show... abren el pager: el tiempo es lectura, no trabajo
    [[ $w[1] == git && $w[2] == (log|diff|show|blame|reflog|shortlog|grep|help) ]] && return
    # 130 = Ctrl+C, 141 = SIGPIPE (cerrar el pager con q): no son fallos
    (( rc == 130 || rc == 141 )) && return
    local t="$(( dt / 60 ))m$(( dt % 60 ))s"
    if (( rc == 0 )); then
        notify-send -a zsh "ok  $t" "$_cmd_line" 2>/dev/null &!
    else
        notify-send -a zsh -u critical "fallo ($rc)  $t" "$_cmd_line" 2>/dev/null &!
    fi
    print -n '\a'
}
zmodload zsh/datetime
add-zsh-hook preexec _notify_preexec
precmd_functions=(_notify_precmd $precmd_functions)   # primero: tiene que leer $? antes que vcs_info

# --- entorno ----------------------------------------------------------------
export EDITOR="nvim"
export VISUAL="nvim"
export PNPM_HOME="$HOME/.local/share/pnpm"

typeset -U path   # sin duplicados en PATH
path=(
    $HOME/.local/bin
    $PNPM_HOME/bin
    $HOME/.local/arm-gnu-toolchain-15.2.rel1-x86_64-aarch64-none-elf/bin
    $HOME/.opencode/bin
    $HOME/.kimi-code/bin
    $path
    $HOME/go/bin
)
export SSH_AUTH_SOCK="$XDG_RUNTIME_DIR/ssh-agent.socket"
export ANDROID_HOME="$HOME/Android/Sdk"
export JAVA_HOME=/usr/lib/jvm/java-21-openjdk

# >>> grok installer >>>
export PATH="$HOME/.grok/bin:$PATH"
fpath=(~/.grok/completions/zsh $fpath)
autoload -Uz compinit && compinit -C
# <<< grok installer <<<
