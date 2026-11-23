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

# claude and codex typed here go to bento through the scripts' folder
# (shellinteg.Typed), first on PATH when fish started. The user's
# config.fish and conf.d run after this file, and one that puts another
# claude's folder first would win. At the first prompt, after all of
# them, the folder goes first again, once; in a sandbox's login shell
# with the rest of what bento put first (BENTO_PATH_FIRST).
function __bento_typed_first --on-event fish_prompt
    functions -e __bento_typed_first
    set -l first
    if set -q BENTO_PATH_FIRST
        set first (string split : -- $BENTO_PATH_FIRST)
        set -e BENTO_PATH_FIRST
    else if set -q BENTO_TYPED_DIR
        set first $BENTO_TYPED_DIR
    end
    test -n "$first"; or return 0
    set -l rest
    for d in $PATH
        contains -- $d $first; or set -a rest $d
    end
    set -gx PATH $first $rest
end
