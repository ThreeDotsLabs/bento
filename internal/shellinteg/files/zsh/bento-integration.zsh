# bento's hooks for zsh: OSC 133 A at each prompt, C with the command
# line when a command starts, D with its exit code when it ends. They
# join precmd_functions and preexec_functions, so a precmd or preexec
# of the user's own runs beside them; zsh hands each hook the same $?.
'builtin' 'unset' 'BENTO_SHELL_INTEGRATION_DIR'
'builtin' 'autoload' '-Uz' 'add-zsh-hook'
'builtin' 'typeset' '-gi' _bento_running=0

_bento_precmd() {
  'builtin' 'local' '-i' code=$?
  if (( _bento_running )); then
    'builtin' 'printf' '\e]133;D;%d\a' "$code"
    _bento_running=0
  fi
  'builtin' 'printf' '\e]133;A\a'
}

_bento_preexec() {
  'builtin' 'local' line="$1"
  line="${line//\%/%25}"
  line="${line//;/%3B}"
  line="${line//$'\n'/%0A}"
  line="${line//$'\r'/%0D}"
  line="${line//$'\a'/%07}"
  line="${line//$'\e'/%1B}"
  _bento_running=1
  'builtin' 'printf' '\e]133;C;cmdline_url=%s\a' "$line"
}

add-zsh-hook precmd _bento_precmd
add-zsh-hook preexec _bento_preexec
