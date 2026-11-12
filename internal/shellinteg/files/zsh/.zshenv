# bento's shell integration for zsh (internal/shellinteg). bento starts
# zsh with ZDOTDIR here, so this file is read first: it puts the user's
# ZDOTDIR back, reads their .zshenv, and in an interactive shell adds the
# hooks that say where each command starts and how it ended (OSC 133).
# zsh reads ZDOTDIR again for each later file, so .zprofile, .zshrc and
# .zlogin are the user's own.
if [[ -n "${BENTO_ZSH_ZDOTDIR+X}" ]]; then
  'builtin' 'export' ZDOTDIR="$BENTO_ZSH_ZDOTDIR"
  'builtin' 'unset' 'BENTO_ZSH_ZDOTDIR'
else
  'builtin' 'unset' 'ZDOTDIR'
fi
{
  'builtin' 'typeset' _bento_file="${ZDOTDIR-$HOME}/.zshenv"
  [[ ! -r "$_bento_file" ]] || 'builtin' 'source' '--' "$_bento_file"
} always {
  # A sandbox's command-not-found hook, when bento turned it on
  # (internal/sandbox/cnf).
  if [[ -n "${BENTO_CNF_ZSH-}" && -r "$BENTO_CNF_ZSH" ]]; then
    'builtin' 'source' '--' "$BENTO_CNF_ZSH"
  fi
  if [[ -o 'interactive' && -n "${BENTO_SHELL_INTEGRATION_DIR-}" ]]; then
    'builtin' 'source' '--' "$BENTO_SHELL_INTEGRATION_DIR/zsh/bento-integration.zsh"
  fi
  'builtin' 'unset' '_bento_file'
}
