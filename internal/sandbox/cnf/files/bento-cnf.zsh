# bento's command-not-found hook for zsh (internal/sandbox/cnf): the
# bash hook's twin, read by zsh's .zshenv here (ZDOTDIR) or a shell tab's
# integration.
command_not_found_handler() {
  local idx="${BENTO_CNF_INDEX:-/opt/bento/bin/cnf/index.tsv}" line=
  if [[ -r $idx ]]; then
    line=$(awk -F '\t' -v n="$1" '$1 == n { print $2; exit }' "$idx" 2>/dev/null)
  fi
  print -u2 -r -- "zsh: command not found: $1"
  [[ -n $line ]] && print -u2 -r -- "$line"
  return 127
}
