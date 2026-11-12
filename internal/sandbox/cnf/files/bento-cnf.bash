# bento's command-not-found hook for bash (internal/sandbox/cnf,
# tools-catalogue G6 b). bento's helper folder holds it in every
# container of bento's image; BASH_ENV names it, so every non-interactive
# bash reads it (Claude Code's Bash tool among them), and a shell tab's
# integration sources it. For a name bento's catalogue knows it says
# where the name is and how to ask for it; for any other it says what
# bash says, nothing more (R25). Exit 127 either way. It reads a local
# index only: no network.
if [ -n "${BENTO_BASH_ENV-}" ] && [ "$BENTO_BASH_ENV" != "${BASH_SOURCE[0]}" ] && [ -r "$BENTO_BASH_ENV" ]; then
  builtin source "$BENTO_BASH_ENV"
fi
command_not_found_handle() {
  # BENTO_CNF_INDEX, not this file's folder: Claude Code's Bash tool
  # runs a snapshot of the shell's functions, from its own file.
  builtin local idx="${BENTO_CNF_INDEX:-/opt/bento/bin/cnf/index.tsv}" line=
  if [ -r "$idx" ]; then
    line=$(awk -F '\t' -v n="$1" '$1 == n { print $2; exit }' "$idx" 2>/dev/null)
  fi
  builtin printf 'bash: %s: command not found\n' "$1" >&2
  [ -n "$line" ] && builtin printf '%s\n' "$line" >&2
  builtin return 127
}
