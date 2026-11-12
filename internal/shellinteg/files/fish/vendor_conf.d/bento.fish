# bento's shell integration for fish (internal/shellinteg): bento puts
# this folder on XDG_DATA_DIRS, and fish reads vendor_conf.d before the
# user's config. The hooks say where each command starts and how it
# ended (OSC 133). fish 4 sends these marks itself; bento takes each
# command once whoever sends them.
status is-interactive; or exit
set -e BENTO_SHELL_INTEGRATION_DIR
if set -q BENTO_FISH_XDG_DATA_DIRS
    set -gx XDG_DATA_DIRS $BENTO_FISH_XDG_DATA_DIRS
    set -e BENTO_FISH_XDG_DATA_DIRS
else
    set -e XDG_DATA_DIRS
end

function __bento_prompt --on-event fish_prompt
    printf '\e]133;A\a'
end

function __bento_preexec --on-event fish_preexec
    set -l line (string escape --style=url -- "$argv[1]")
    printf '\e]133;C;cmdline_url=%s\a' "$line"
end

function __bento_postexec --on-event fish_postexec
    printf '\e]133;D;%d\a' $status
end
