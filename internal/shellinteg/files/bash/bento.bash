# bento's shell integration for bash (internal/shellinteg). bento
# starts bash with --rcfile pointing here: it reads ~/.bashrc, as bash
# would have, then adds the hooks that say where each command
# starts and how it ended (OSC 133): A at each prompt, C with the command
# line when one starts (the DEBUG trap), D with its exit code when the
# next prompt comes (PROMPT_COMMAND). A sandbox's shell is a login one
# (BENTO_BASH_LOGIN): bash reads no --rcfile then, so this file reads
# what bash -l would have instead.
if [ -n "${BENTO_BASH_LOGIN-}" ]; then
  builtin unset BENTO_BASH_LOGIN
  [ -r /etc/profile ] && builtin source /etc/profile
  for _bento_file in "$HOME/.bash_profile" "$HOME/.bash_login" "$HOME/.profile"; do
    if [ -r "$_bento_file" ]; then
      builtin source "$_bento_file"
      break
    fi
  done
  builtin unset _bento_file
  # /etc/profile sets PATH anew (Debian's does): bento's folders, the
  # helper's and sudo's stand-in, go back in front.
  [ -n "${BENTO_PATH_FIRST-}" ] && PATH="$BENTO_PATH_FIRST:$PATH"
else
  [ -r "$HOME/.bashrc" ] && builtin source "$HOME/.bashrc"
fi
# claude and codex typed here go to bento through the scripts' folder
# (shellinteg.Typed), first on PATH when bash started. The user's own
# files ran since, and one that puts another claude's folder first
# (claude's installer writes ~/.local/bin into them) would win: the
# folder goes first again, after all of them.
if [ -n "${BENTO_TYPED_DIR-}" ]; then
  _bento_rest=":$PATH:"
  while [[ "$_bento_rest" == *":$BENTO_TYPED_DIR:"* ]]; do
    _bento_rest="${_bento_rest/":$BENTO_TYPED_DIR:"/:}"
  done
  _bento_rest="${_bento_rest#:}"
  _bento_rest="${_bento_rest%:}"
  PATH="$BENTO_TYPED_DIR${_bento_rest:+:$_bento_rest}"
  builtin unset _bento_rest
fi
builtin unset BENTO_SHELL_INTEGRATION_DIR BENTO_PATH_FIRST
# A sandbox's command-not-found hook, when bento turned it on
# (internal/sandbox/cnf): an interactive bash reads no BASH_ENV.
if [ -n "${BENTO_CNF_BASH-}" ] && [ -r "$BENTO_CNF_BASH" ]; then
  builtin source "$BENTO_CNF_BASH"
fi

_bento_running=0
_bento_prompt=0
_bento_hist=

_bento_preexec() {
  [ "$_bento_prompt" = 1 ] || return 0
  [ -n "${COMP_LINE-}" ] && return 0
  builtin local line
  line=$(HISTTIMEFORMAT= builtin history 1 2>/dev/null)
  # Return at an empty prompt runs only PROMPT_COMMAND: no command. A
  # subshell's trap keeps the last BASH_COMMAND too, so the history
  # tells them apart.
  [[ "$BASH_COMMAND" == _bento_precmd_start* && "$line" == "$_bento_hist" ]] && return 0
  _bento_prompt=0
  _bento_running=1
  line="${line#"${line%%[![:space:]]*}"}"
  line="${line#"${line%%[![:digit:]]*}"}"
  line="${line#"${line%%[![:space:]*]*}"}"
  [ -n "$line" ] || line="$BASH_COMMAND"
  line="${line//\%/%25}"
  line="${line//;/%3B}"
  line="${line//$'\n'/%0A}"
  line="${line//$'\r'/%0D}"
  line="${line//$'\a'/%07}"
  line="${line//$'\e'/%1B}"
  builtin printf '\e]133;C;cmdline_url=%s\a' "$line"
}

_bento_precmd_start() {
  builtin local code=$?
  _bento_prompt=0
  if [ "$_bento_running" = 1 ]; then
    builtin printf '\e]133;D;%d\a' "$code"
    _bento_running=0
  fi
  return $code
}

_bento_precmd_end() {
  _bento_hist=$(HISTTIMEFORMAT= builtin history 1 2>/dev/null)
  builtin printf '\e]133;A\a'
  _bento_prompt=1
}

if [[ "$(builtin declare -p PROMPT_COMMAND 2>/dev/null)" == "declare -a"* ]]; then
  PROMPT_COMMAND=(_bento_precmd_start "${PROMPT_COMMAND[@]}" _bento_precmd_end)
else
  PROMPT_COMMAND="_bento_precmd_start${PROMPT_COMMAND:+; $PROMPT_COMMAND}; _bento_precmd_end"
fi
# The user's own DEBUG trap (bash-preexec, atuin, starship) runs after
# ours, with the status it would have seen.
_bento_user_debug=
_bento_keep_debug() { _bento_user_debug=$2; }
_bento_status() { return "$1"; }
_bento_debug() {
  builtin local s=$?
  _bento_preexec
  if [ -n "$_bento_user_debug" ]; then
    _bento_status "$s"
    builtin eval -- "$_bento_user_debug"
  fi
  _bento_status "$s"
}
_bento_trap=$(builtin trap -p DEBUG)
[ -n "$_bento_trap" ] && builtin eval "_bento_keep_debug ${_bento_trap#trap }"
builtin unset _bento_trap
builtin trap '_bento_debug' DEBUG
