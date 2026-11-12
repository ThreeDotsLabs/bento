# bento's command-not-found hook for zsh (internal/sandbox/cnf). An
# agent's zsh starts with ZDOTDIR here, so this file is read first: it
# puts the user's ZDOTDIR back, reads their .zshenv, then defines the
# hook. zsh reads ZDOTDIR again for each later file, so the rest are the
# user's own.
'builtin' 'typeset' _bento_cnf_dir="${${(%):-%x}:A:h:h}"
if [[ -n "${BENTO_CNF_ZDOTDIR+X}" ]]; then
  'builtin' 'export' ZDOTDIR="$BENTO_CNF_ZDOTDIR"
  'builtin' 'unset' 'BENTO_CNF_ZDOTDIR'
else
  'builtin' 'unset' 'ZDOTDIR'
fi
[[ ! -r "${ZDOTDIR-$HOME}/.zshenv" ]] || 'builtin' 'source' '--' "${ZDOTDIR-$HOME}/.zshenv"
'builtin' 'source' '--' "$_bento_cnf_dir/bento-cnf.zsh"
'builtin' 'unset' '_bento_cnf_dir'
