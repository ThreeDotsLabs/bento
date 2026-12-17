package gitdiff

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

func RebaseStack(base string, branches []string, believed map[string]string) (script string, args []string) {
	args = []string{base}
	for _, br := range branches {
		args = append(args, br, believed[br])
	}
	return rebaseStackScript, args
}

func RebaseStackLine(place, base string, branches []string, believed map[string]string) string {
	script, args := RebaseStack(base, branches, believed)
	words := []string{"env", "BENTO_PLACE=" + shellQuote(place), "sh", "-c", shellQuote(script), "rebase-stack"}
	for _, a := range args {
		words = append(words, shellQuote(a))
	}
	return strings.Join(words, " ")
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

const StackRecordsDir = git.StackRecordsDir

const rebaseStackScript = `set -eu
place=${BENTO_PLACE:-$(uname -n)}
git replay -h >/dev/null 2>&1 || [ $? -eq 129 ] || { printf 'Rebase Stack needs git 2.44 on %s: it has %s.\n' "$place" "$(git version | sed 's/^git version //')"; exit 1; }
# A newer git's replay moves the refs it replays unless it is told to print
# their new tips; before it, printing is all it does.
printOnly=""
if git replay -h 2>&1 | grep -q -e '--ref-action'; then printOnly=--ref-action=print; fi
base=$1
shift
n=0
while [ $# -gt 1 ]; do
  n=$((n + 1))
  eval "b$n=\$1; d$n=\$2"
  shift 2
done
v() { eval "printf '%s' \"\${$1}\""; }
tmp=$(mktemp -d)
# The stack's records and the repository's lock. A record is "began
# ‹date›", "base ‹base›", one "branch old new worktree" line each, and a
# "mark branch" line flushed before that branch's worktree is written;
# it is removed with its held tips once every branch is at its new tip
# here and on origin. Its name is the stack's key (its base and
# branches). The lock is the press's and the finish's.
key=$( { printf '%s\n' "$base"; i=1; while [ $i -le $n ]; do v b$i; echo; i=$((i + 1)); done; } | git hash-object --stdin)
common=$(cd "$(git rev-parse --git-common-dir)" && pwd -P)
recs="$common/bento-rebase-stacks"
mkdir -p "$recs"
lock="$recs/stack.lock"
# The lock names its process: its pid, its start in seconds since the
# epoch (no TZ or locale in it) and the time it was taken. It is dead
# when that process is gone or the pid's process started more than 2 s
# from it; a lock of a pid alone is dead after the longest step, 10
# minutes; a blank one is nobody's. It is made whole in one step, a
# prepared file linked into place (a link refuses an existing file), so
# no one reads it half written (failed-move §8g.63); a dead one is read
# again before it goes. bento's Go asks a lock's process with this same
# startOf (gitdiff.stackStartOf).
startOf() {
  case $(uname -s) in
  Linux)
    [ -r "/proc/$1/stat" ] || return 0
    t=$(sed 's/.*) //' "/proc/$1/stat" | awk '{ print $20 }')
    bt=$(awk '$1 == "btime" { print $2 }' /proc/stat)
    hz=$(getconf CLK_TCK)
    echo $((bt + t / hz))
    ;;
  *)
    e=$(ps -o etime= -p "$1" 2>/dev/null | tr -d ' ' || true)
    [ -n "$e" ] || return 0
    echo $(($(date +%s) - $(printf '%s\n' "$e" | awk '{ d = 0; t = $0; i = index(t, "-"); if (i) { d = substr(t, 1, i - 1); t = substr(t, i + 1) } k = split(t, p, ":"); s = 0; for (j = 1; j <= k; j++) s = s * 60 + p[j]; print d * 86400 + s }')))
    ;;
  esac
}
me="$$ $(startOf $$) $(date +%H:%M)"
unlock() { if [ "$(cat "$lock" 2>/dev/null || true)" = "$me" ]; then rm -f "$lock"; fi; rm -rf "$tmp"; }
trap unlock EXIT
trap 'exit 1' HUP INT TERM
# lockDead ‹held› [‹file›]: the lock's test, of the lock or of a
# prepared file (its age is that file's).
lockDead() {
  at=${2:-$lock}
  set -- $1
  [ -n "${1:-}" ] || return 0
  kill -0 "$1" 2>/dev/null || return 0
  case ${2:-} in
  '' | *[!0-9]*) ;;
  *)
    now=$(startOf "$1")
    if [ -n "$now" ]; then
      d=$((now - $2))
      [ $d -ge -2 ] && [ $d -le 2 ] && return 1
      return 0
    fi
    ;;
  esac
  [ -n "$(find "$at" -mmin +10 2>/dev/null)" ]
}
runsAlready() {
  if [ ! -e "$lock" ]; then
    printf 'Rebase Stack couldn'"'"'t make its lock %s: nothing was rebased.\n' "$lock"
    exit 1
  fi
  set -- $1
  printf 'Rebase Stack already runs for this stack (process %s%s).\n' "${1:-?}" "${3:+, since $3}"
  exit 1
}
# takeLock: a prepared file linked into place; where the place can't
# link (no lock there after a failed ln), the refusing create
# (failed-move §8h.67).
takeLock() {
  printf '%s\n' "$me" 2>/dev/null >"$lock.$$.new" && ln "$lock.$$.new" "$lock" 2>/dev/null && { rm -f "$lock.$$.new"; return 0; }
  rm -f "$lock.$$.new"
  [ ! -e "$lock" ] || return 1
  (set -C; printf '%s\n' "$me" >"$lock") 2>/dev/null
}
# stillMine: the lock is still this press's; one that another press took
# over (a pid alone past 10 minutes) stops this one before its next
# write, with what it wrote kept (failed-move §8f.56).
stillMine() {
  [ "$(cat "$lock" 2>/dev/null || true)" = "$me" ] && return 0
  echo 'another Rebase Stack took this stack over: this one stopped, and nothing it had written is lost.'
  exit 1
}
if ! takeLock; then
  held=$(cat "$lock" 2>/dev/null || true)
  if lockDead "$held" && [ "$(cat "$lock" 2>/dev/null || true)" = "$held" ]; then
    rm -f "$lock"
    takeLock || runsAlready "$(cat "$lock" 2>/dev/null || true)"
  else
    runsAlready "$held"
  fi
fi
# Prepared files of presses whose process is gone (a press killed
# between its prepared file and the link) go, by the lock's own test.
for f in "$lock".*.new; do
  [ -e "$f" ] && [ "$f" != "$lock.$$.new" ] || continue
  if lockDead "$(cat "$f" 2>/dev/null || true)" "$f"; then rm -f "$f"; fi
done

# A branch gone on origin is rebased here and not pushed (failed-move
# §8f.53): its stale copy of origin's goes, as a fetch --prune would.
git ls-remote --heads origin >"$tmp/remote"
set -- "+refs/heads/$base:refs/remotes/origin/$base"
i=1
while [ $i -le $n ]; do
  b=$(v b$i)
  if awk -v r="refs/heads/$b" '$2 == r { f = 1 } END { exit !f }' "$tmp/remote"; then
    set -- "$@" "+refs/heads/$b:refs/remotes/origin/$b"
  else
    eval "gone$i=yes"
    if git rev-parse -q --verify "refs/remotes/origin/$b" >/dev/null; then git update-ref -d "refs/remotes/origin/$b"; fi
  fi
  i=$((i + 1))
done
printf 'Fetching %s and %d branches…\n' "$base" "$n"
git fetch --no-tags origin "$@"

# The record of this stack: the first that names one of its branches,
# else a new one by the key.
rec="$recs/$key"
for f in "$recs"/*; do
  case $f in *.lock | *.new) continue ;; esac
  [ -f "$f" ] || continue
  i=1
  while [ $i -le $n ]; do
    if awk -v b="$(v b$i)" '$1 == b && $1 != "began" && NF >= 3 { found = 1 } END { exit !found }' "$f"; then
      rec=$f
      break 2
    fi
    i=$((i + 1))
  done
done

# isGone ‹i›: branch i is gone on origin.
isGone() { [ "$(eval "printf '%s' \"\${gone$1:-}\"")" = yes ]; }

# push [rebased]: pushes every branch origin still has, leased on what
# was read of it; with rebased, says the end by name.
push() {
  how=${1:-}
  set --
  pushed=""
  gone=""
  i=1
  while [ $i -le $n ]; do
    b=$(v b$i)
    if isGone $i; then
      gone="$gone${gone:+, }$b"
      printf '%s is gone on origin: rebased here, not pushed.\n' "$b"
    else
      set -- "$@" "--force-with-lease=$b:refs/remotes/origin/$b"
      pushed="$pushed${pushed:+, }$b"
    fi
    i=$((i + 1))
  done
  if [ -n "$pushed" ]; then
    set -- "$@" origin
    i=1
    while [ $i -le $n ]; do
      isGone $i || set -- "$@" "$(v b$i)"
      i=$((i + 1))
    done
    echo 'Pushing…'
    # A press that ends by itself is no cut: its record goes with the
    # failed push (failed-move §8h.68c).
    git push "$@" || { dropRecord; echo 'The stack was rebased here but not pushed: git said why above. Rebase Stack again pushes it.'; exit 1; }
  fi
  dropRecord
  [ "$how" = rebased ] || return 0
  end="Stack rebased:"
  [ -z "$pushed" ] || end="$end $pushed on $base, pushed."
  if [ -n "$gone" ]; then
    case $gone in *,*) end="$end $gone are gone on origin: not pushed." ;; *) end="$end $gone is gone on origin: not pushed." ;; esac
  fi
  printf '%s\n' "$end"
}

# dropRecord ends this press's record and its held tips.
dropRecord() {
  [ -f "$rec" ] || return 0
  git for-each-ref --format='delete %(refname)' "refs/bento/stack/${rec##*/}/" | git update-ref --stdin
  rm -f "$rec"
}

# isWorktree ‹folder›: a checkout of this repository is there.
isWorktree() {
  [ -d "$1" ] || return 1
  c=$(cd "$1" 2>/dev/null && git rev-parse --git-common-dir 2>/dev/null) || return 1
  [ "$(cd "$1" && cd "$c" && pwd -P)" = "$common" ]
}

# refAt ‹branch›: its commit here, "" for none.
refAt() { git rev-parse -q --verify "refs/heads/$1" || true; }

# wtOf ‹branch›: the worktree git says has the branch checked out, read
# at each press: one that moved is found where it is now.
git worktree list --porcelain >"$tmp/worktrees"
wtOf() {
  while IFS= read -r line; do
    case $line in
    "worktree "*) w=${line#"worktree "} ;;
    "branch refs/heads/$1") printf '%s\n' "$w" ;;
    esac
  done <"$tmp/worktrees" | head -n 1
}

# notOn ‹folder› ‹branch›: a worktree that bento or the record holds for
# the branch is on something else now: said once, and nothing is
# written there.
said=""
notOn() {
  [ -n "$1" ] && isWorktree "$1" || return 0
  case " $said " in *" $1 "*) return 0 ;; esac
  said="$said $1"
  now=$(git -C "$1" symbolic-ref -q --short HEAD 2>/dev/null || true)
  printf '%s is on %s now, not %s: its files are left as they are.\n' "$1" "${now:-no branch}" "$2"
}

# inStack ‹branch›: it is a branch of this press's stack.
inStack() {
  j=1
  while [ $j -le $n ]; do
    [ "$(v b$j)" = "$1" ] && return 0
    j=$((j + 1))
  done
  return 1
}

# opOpen ‹worktree›: a merge, rebase, cherry-pick, revert or bisect of
# the user's is open there.
opOpen() {
  g=$(git -C "$1" rev-parse --absolute-git-dir) || return 0
  for f in MERGE_HEAD CHERRY_PICK_HEAD REVERT_HEAD BISECT_LOG rebase-merge rebase-apply; do
    [ ! -e "$g/$f" ] || return 0
  done
  return 1
}

# A record of a cut press (rec, found by any of this stack's branches)
# was finished by bento before this press (gitdiff.FinishStackRecords:
# refs only); what it kept stays until this press makes its worktrees
# clean, below. Nothing is ever written back (failed-move §8f.51).
oldrec=""
if [ -f "$rec" ]; then
  oldrec=$rec
  rec="$recs/$key"
  [ ! -f "$rec" ] || rec="$recs/$key-$$"
fi
when=$(date '+%Y-%m-%d %H:%M')

# Lists of paths are NUL-separated and handed on as arguments, never
# read by lines (failed-move §8h.66): a quote, a tab, a newline or a
# backslash in a name is a name like any other.
# firstOf ‹file›: its first name, whole.
firstOf() { xargs -0 sh -c 'printf "%s" "$1"; exit 255' sh <"$1" 2>/dev/null || true; }
# countOf ‹file›: how many names.
countOf() { tr -cd '\000' <"$1" | wc -c | tr -d ' '; }
# joinOf ‹file›: the names, comma-separated.
# nthOf ‹file› ‹n›: its nth name, whole.
nthOf() { printf 0 >"$tmp/nth"; K=$2 xargs -0 sh -c 'n=$(cat "$0"); for a; do n=$((n + 1)); if [ "$n" -eq "$K" ]; then printf "%s" "$a"; exit 255; fi; done; printf "%s" "$n" >"$0"' "$tmp/nth" <"$1" 2>/dev/null || true; }
# bothOf ‹a› ‹b›: the number of the first line of b that a holds too,
# nothing for none; one pass over each (failed-move §8i.76). An empty a
# holds nothing: its lines are b's, and none is printed.
bothOf() {
  awk 'NR == FNR { a[$0]; next } ($0 in a) { print FNR; exit }' "$1" "$2"
}
joinOf() { xargs -0 sh -c 'printf "%s" "$1"; shift; for a; do printf ", %s" "$a"; done' sh <"$1"; }

# inTheWay ‹worktree› ‹old› ‹new›: the files git doesn't track there
# (untracked or ignored) where new adds one or where a folder of one
# comes, into $tmp/way; git's answer (ls-files -o) for what is at or
# under an added path, and for a folder an added path is under, a file
# or link at it that the index doesn't hold. git lists paths in order,
# so a folder the path before had is one looked at already: the look
# keeps no marks of its own, and no name a repository holds (its bytes,
# its length, its depth) is one it has to write (failed-move §8i.74).
inTheWay() {
  : >"$tmp/way"
  git -C "$1" diff -z --name-only --no-renames --ignore-submodules=none --diff-filter=A "$2" "$3" >"$tmp/added" || return 1
  [ -s "$tmp/added" ] || return 0
  xargs -0 git -C "$1" --literal-pathspecs ls-files -z -o -- <"$tmp/added" >>"$tmp/way" || return 1
  xargs -0 sh -c '
    w=$1 t=$2 prev=""; shift 2
    for p; do
      s=$p
      while [ "${s%/*}" != "$s" ]; do
        s=${s%/*}
        case $prev in "$s"/*) break ;; esac
        if { [ -f "$w/$s" ] || [ -L "$w/$s" ]; } && ! git -C "$w" rev-parse -q --verify ":0:$s" >/dev/null 2>&1; then
          printf "%s\0" "$s" >>"$t/way"
        fi
      done
      prev=$p
    done' sh "$1" "$tmp" <"$tmp/added" || return 1
}

# indexStep, run by xargs over NUL-separated paths with ‹worktree› ‹old›
# ‹new› ‹tmp› first: tells the index what the disk already holds, and
# nothing else (failed-move §8g.59, §8h.64, §8h.65). An entry is touched
# only where the index holds the old side's (same mode and blob; none
# where the old side has none): recorded where the disk holds exactly
# the new side's, removed where the new side has none and no file and
# no link is at the path (a folder there is not the old file, nor is a
# file reached through a link or a file in a folder's place). The
# forward finish runs it only on an index that holds nothing but both
# tips' entries (§8i.73). A path whose index is the old side's
# and whose disk is neither side's is the user's change: in
# $tmp/changed. Removals run first (a pass of their own), so a path
# whose kind main's move changes is recorded like any other.
indexStep='
w=$1 o=$2 n=$3 t=$4; shift 4
side() {
  e=$(git -C "$w" --literal-pathspecs ls-tree "$1" -- "$p" | head -n 1 | cut -f 1) || exit 1
  case $e in *" blob "*) printf "%s %s" "${e%% *}" "${e##* }" ;; *" commit "*) printf "sub" ;; esac
}
there() {
  s=$p
  while [ "${s%/*}" != "$s" ]; do
    s=${s%/*}
    [ -d "$w/$s" ] && [ ! -L "$w/$s" ] || return 1
  done
  [ -f "$w/$p" ] || [ -L "$w/$p" ]
}
onDisk() {
  f="$w/$p"
  there || return 1
  case $1 in
  120000) [ -L "$f" ] && [ "$(readlink "$f" | tr -d "\n" | git -C "$w" hash-object --stdin)" = "$2" ] ;;
  100755) [ -f "$f" ] && [ ! -L "$f" ] && [ -x "$f" ] && [ "$(git -C "$w" hash-object -- "$p")" = "$2" ] ;;
  100644) [ -f "$f" ] && [ ! -L "$f" ] && { [ ! -x "$f" ] || [ "$(git -C "$w" config --bool core.fileMode)" = false ]; } && [ "$(git -C "$w" hash-object -- "$p")" = "$2" ] ;;
  *) false ;;
  esac
}
for p; do
  old=$(side "$o") && new=$(side "$n") || exit 1
  [ "$old" != sub ] && [ "$new" != sub ] || continue
  idx=""
  if b=$(git -C "$w" rev-parse -q --verify ":0:$p" 2>/dev/null); then
    idx="$(git -C "$w" --literal-pathspecs ls-files -s -- "$p" | head -n 1 | cut -d " " -f 1) $b"
  fi
  [ "$idx" != "$new" ] || continue
  if [ -z "$new" ]; then
    if there; then
      onDisk ${old% *} ${old#* } || printf "%s\0" "$p" >>"$t/changed"
      continue
    fi
    git -C "$w" update-index --force-remove -- "$p" || exit 1
  elif onDisk ${new% *} ${new#* }; then
    git -C "$w" update-index --add --cacheinfo "${new% *},${new#* },$p" || exit 1
  elif [ -n "$old" ] && there && ! onDisk ${old% *} ${old#* }; then
    printf "%s\0" "$p" >>"$t/changed"
  fi
done
'

# stopped ‹worktree› ‹what git couldn't do›: bento's line after git's.
stopped() {
  printf 'The stack stopped at %s: git couldn'"'"'t %s (its line above says why). Nothing else was changed; Rebase Stack again goes on from it.\n' "$1" "$2"
}

# forward ‹worktree› ‹branch› ‹old› ‹new›: a write the cut left half
# way goes on (failed-move §8g.59, §8h). The index step tells the index
# what the disk already holds; git's own refusing read-tree from the
# old tip to the new writes the rest, as the uncut press does. Each stop
# names the path bento looked at; nothing is written there and the
# branch doesn't move. It is called under || (errexit is off in it):
# each command is checked.
forward() {
  g=$(git -C "$1" rev-parse --absolute-git-dir) || return 1
  if [ -e "$g/index.lock" ]; then
    printf '%s: %s/index.lock was left by the cut git: remove it once no git runs there, then Rebase Stack.\n' "$1" "$g"
    return 1
  fi
  : >"$tmp/changed"
  # The index holds nothing but both tips' entries, or the finish
  # writes nothing: an entry that is neither tip's (a new path, other
  # bytes, another mode, an unmerged stage) is the user's, staged since
  # the cut (failed-move §8i.73). One read of the whole index against
  # each tip; git quotes a name it lists by lines, so the lines compare
  # whole, and the name said is the same record of its NUL list. No
  # setting of the repository's or the user's narrows it: a submodule
  # entry .gitmodules says to ignore is read too (§8i.75). A comparison
  # that fails, or an answer that isn't a line's number, stops it:
  # nothing is written (§8i.76).
  if ! { git -C "$1" -c core.quotepath=on diff-index --cached --ignore-submodules=none --no-renames --name-only "$4" -- >"$tmp/notnew.q" &&
    git -C "$1" diff-index --cached --ignore-submodules=none --no-renames --name-only -z "$4" -- >"$tmp/notnew" &&
    git -C "$1" -c core.quotepath=on diff-index --cached --ignore-submodules=none --no-renames --name-only "$3" -- >"$tmp/notold.q" &&
    k=$(bothOf "$tmp/notold.q" "$tmp/notnew.q"); }; then
    stopped "$1" "check the write"
    return 1
  fi
  case $k in
  "") ;;
  *[!0-9]*)
    stopped "$1" "check the write"
    return 1
    ;;
  *)
    m=$(nthOf "$tmp/notnew" "$k")
    if [ -z "$m" ]; then
      stopped "$1" "check the write"
      return 1
    fi
    printf '%s: %s has a change you staged since the cut: unstage it or set it aside, then Rebase Stack.\n' "$1" "$m"
    return 1
    ;;
  esac
  if ! { git -C "$1" diff -z --name-only --no-renames --ignore-submodules=none --diff-filter=D "$3" "$4" >"$tmp/forward" &&
    xargs -0 sh -c "$indexStep" sh "$1" "$3" "$4" "$tmp" <"$tmp/forward" &&
    git -C "$1" diff -z --name-only --no-renames --ignore-submodules=none --diff-filter=d "$3" "$4" >"$tmp/forward" &&
    xargs -0 sh -c "$indexStep" sh "$1" "$3" "$4" "$tmp" <"$tmp/forward" &&
    git -C "$1" update-index -q --refresh >&2; }; then
    stopped "$1" "record what the cut had written"
    return 1
  fi
  # Files git doesn't track where the new side adds one: git's read-tree
  # writes over an ignored one, so its answer (ls-files -o) stops it, as
  # it stops the uncut press.
  if ! inTheWay "$1" "$3" "$4"; then
    stopped "$1" "check the write"
    return 1
  fi
  if [ -s "$tmp/way" ]; then
    printf '%s: %s changed since the cut: discard it or set it aside, then Rebase Stack.\n' "$1" "$(firstOf "$tmp/way")"
    return 1
  fi
  if ! git -C "$1" read-tree -m -u -n "$3" "$4" 2>"$tmp/refused"; then
    cat "$tmp/refused" >&2
    if [ -s "$tmp/changed" ] && grep -q -e 'would be overwritten' -e 'not uptodate' -e 'would lose untracked' -e 'would be removed' "$tmp/refused"; then
      printf '%s: %s changed since the cut: discard it or set it aside, then Rebase Stack.\n' "$1" "$(firstOf "$tmp/changed")"
    else
      stopped "$1" "check the write"
    fi
    return 1
  fi
  if ! git -C "$1" read-tree -m -u "$3" "$4"; then
    printf 'The stack stopped at %s: git couldn'"'"'t write its files (its line above says why). What was written stays; Rebase Stack again goes on from it.\n' "$1"
    return 1
  fi
  if ! git update-ref "refs/heads/$2" "$4" "$3"; then
    stopped "$1" "move $2"
    return 1
  fi
  printf '%s: the write the cut left half way is finished.\n' "$2"
}

if [ -n "$oldrec" ]; then
  set -f
  while IFS= read -r line <&3; do
    case $line in "began "* | "base "* | "mark "*) continue ;; esac
    set -- $line
    [ $# -ge 3 ] || continue
    inStack "$1" && grep -qx "mark $1" "$oldrec" || continue
    w=$(wtOf "$1")
    [ -n "$w" ] && [ "$(refAt "$1")" = "$2" ] && [ "$(git -C "$w" rev-parse HEAD)" = "$2" ] || continue
    ! opOpen "$w" || continue
    forward "$w" "$1" "$2" "$3" || exit 1
  done 3<"$oldrec"
  set +f
fi
# What the cut's record holds of a branch now at its new tip is done:
# it goes with its held tip, and the record with its last entry.
if [ -n "$oldrec" ]; then
  set -f
  while IFS= read -r line; do
    case $line in
    "began "* | "base "*) printf '%s\n' "$line" ;;
    "mark "*) b=${line#mark }; [ "$(refAt "$b")" = "$(awk -v b="$b" '$1 == b && NF >= 3 { print $3 }' "$oldrec")" ] || printf '%s\n' "$line" ;;
    *)
      set -- $line
      if [ $# -ge 3 ] && [ "$(refAt "$1")" = "$3" ]; then
        git update-ref -d "refs/bento/stack/${oldrec##*/}/$1" 2>/dev/null || true
        continue
      fi
      printf '%s\n' "$line"
      ;;
    esac
  done <"$oldrec" >"$oldrec.new"
  set +f
  if [ "$(grep -c -v -e '^began ' -e '^base ' -e '^mark ' "$oldrec.new")" -eq 0 ]; then rm -f "$oldrec" "$oldrec.new"; oldrec=""; else mv -f "$oldrec.new" "$oldrec"; fi
fi

up=yes
below="refs/remotes/origin/$base"
i=1
while [ $i -le $n ]; do
  b=$(v b$i)
  d=$(v d$i)
  if isGone $i; then
    git rev-parse -q --verify "refs/heads/$b" >/dev/null || { printf '%s is gone on origin and not here: there is nothing of it to rebase.\n' "$b"; exit 1; }
  else
    if ! git rev-parse -q --verify "refs/heads/$b" >/dev/null; then git branch "$b" "refs/remotes/origin/$b"; fi
    # origin's commits are here, as they are or rebased (git cherry: "-"
    # for each that has its copy here).
    if git cherry "refs/heads/$b" "refs/remotes/origin/$b" | grep -q '^+'; then printf '%s has commits on origin that are not here: pull them first.\n' "$b"; exit 1; fi
  fi
  git merge-base --is-ancestor "$below" "refs/heads/$b" || up=no
  below="refs/heads/$b"
  w=$(wtOf "$b")
  if [ -n "$d" ] && [ -d "$d" ]; then
    if [ -n "$w" ] && [ "$(cd "$d" && pwd -P)" = "$(cd "$w" && pwd -P)" ]; then w=$d; else notOn "$d" "$b"; fi
  fi
  eval "w$i=\$w"
  i=$((i + 1))
done

if [ "$up" = yes ]; then
  echo 'Already up to date.'
  push
  exit 0
fi

# Files are written: every worktree of the stack is clean first.
i=1
while [ $i -le $n ]; do
  w=$(v w$i)
  if [ -n "$w" ] && [ -n "$(git -C "$w" status --porcelain --untracked-files=no)" ]; then
    printf '%s has uncommitted changes in %s: commit or stash them first.\n' "$(v b$i)" "$w"
    exit 1
  fi
  i=$((i + 1))
done

# What the cut's record kept of this stack's branches is this press's
# now: each such worktree is clean and goes to the new tips. What it
# kept of a branch whose worktree is on something else now, or of a
# branch that left the stack, stays.
if [ -n "${oldrec:-}" ] && [ -f "$oldrec" ]; then
  set -f
  while IFS= read -r line; do
    case $line in
    "began "* | "base "*) printf '%s\n' "$line" ;;
    "mark "*) ;;
    *)
      set -- $line
      [ $# -ge 3 ] || continue
      w=$(wtOf "$1")
      if inStack "$1" && { ! isWorktree "${4:-}" || { [ -n "$w" ] && [ "$(cd "$4" && pwd -P)" = "$(cd "$w" && pwd -P)" ]; }; }; then
        git update-ref -d "refs/bento/stack/${oldrec##*/}/$1" 2>/dev/null || true
        continue
      fi
      printf '%s\n' "$line"
      ;;
    esac
  done <"$oldrec" >"$oldrec.new"
  set +f
  if [ "$(grep -c -v -e '^began ' -e '^base ' "$oldrec.new")" -eq 0 ]; then rm -f "$oldrec" "$oldrec.new"; else mv -f "$oldrec.new" "$oldrec"; fi
fi

printf 'Replaying the stack onto origin/%s…\n' "$base"
# Branch by branch, bottom first, each onto the one below as it is now
# (rebased by this press, or before it): a branch already on it doesn't
# move. A branch's own commits are those that neither the base nor the
# branch below (here before this press, and on origin) have, so a stack
# whose lower branches were rebased already is rebased fresh.
onto="refs/remotes/origin/$base"
i=1
while [ $i -le $n ]; do
  b=$(v b$i)
  old=$(git rev-parse "refs/heads/$b")
  new=""
  if ! git merge-base --is-ancestor "$onto" "refs/heads/$b"; then
    set -- "^refs/remotes/origin/$base"
    if [ $i -gt 1 ]; then
      p=$(v b$((i - 1)))
      set -- "$@" "^$(v old$((i - 1)))"
      if git rev-parse -q --verify "refs/remotes/origin/$p" >/dev/null; then set -- "$@" "^refs/remotes/origin/$p"; fi
    fi
    if ! out=$(git replay $printOnly --onto "$onto" "$@" "refs/heads/$b"); then
      # replay says nothing of a conflict: the commit is the first whose
      # merge onto what is replayed before it fails.
      cur=$onto
      for c in $(git rev-list --reverse --no-merges "$@" "refs/heads/$b"); do
        if ! next=$(git merge-tree --write-tree --no-messages --merge-base="$c^" "$cur" "$c" 2>/dev/null); then
          printf 'nothing was rebased: commit %s (%s) conflicts with origin/%s: rebase its branch onto it by hand, then Rebase Stack again.\n' "$(git rev-parse --short "$c")" "$(git log -1 --format=%s "$c")" "$base"
          exit 1
        fi
        cur=$(printf '%s\n' "$next" | head -n 1)
      done
      echo 'nothing was rebased: git replay stopped (its line above says why).'
      exit 1
    fi
    new=$(printf '%s\n' "$out" | awk -v r="refs/heads/$b" '$2 == r { print $3 }')
  fi
  eval "old$i=\$old; new$i=\$new"
  onto=${new:-$old}
  i=$((i + 1))
done

# The record, then a ref under refs/bento/ holding each new tip (replay
# made them unreachable) until the record ends (failed-move §8f.52).
{
  printf 'began %s\nbase %s\n' "$when" "$base"
  i=1
  while [ $i -le $n ]; do
    if [ -n "$(v new$i)" ]; then printf '%s %s %s %s\n' "$(v b$i)" "$(v old$i)" "$(v new$i)" "$(v w$i)"; fi
    i=$((i + 1))
  done
} >"$rec"
i=1
while [ $i -le $n ]; do
  if [ -n "$(v new$i)" ]; then printf 'update refs/bento/stack/%s/%s %s\n' "${rec##*/}" "$(v b$i)" "$(v new$i)"; fi
  i=$((i + 1))
done | git update-ref --stdin

i=1
while [ $i -le $n ]; do
  w=$(v w$i)
  if [ -n "$w" ] && [ -n "$(v new$i)" ]; then
    inTheWay "$w" "$(v old$i)" "$(v new$i)" || { printf 'nothing was rebased: %s: git couldn'"'"'t say what is in the way (its line above says why).\n' "$w"; dropRecord; exit 1; }
    if [ -s "$tmp/way" ]; then
      many=$(countOf "$tmp/way")
      list=$(joinOf "$tmp/way")
      verb=is
      [ "$many" -eq 1 ] || verb=are
      printf 'nothing was rebased: %s: %s %s in the way of the new %s (git doesn'"'"'t track it there): move it away, then rebase the stack again.\n' "$w" "$list" "$verb" "$(v b$i)"
      dropRecord
      exit 1
    fi
    git -C "$w" read-tree -m -u -n "$(v old$i)" "$(v new$i)" || { printf 'nothing was rebased: %s: git can'"'"'t update its files (its line above says why).\n' "$w"; dropRecord; exit 1; }
  fi
  i=$((i + 1))
done

# Each worktree is marked in the record, flushed, before its files are
# written: the finish moves only a marked worktree's branch.
i=1
while [ $i -le $n ]; do
  w=$(v w$i)
  if [ -n "$w" ] && [ -n "$(v new$i)" ]; then
    stillMine
    { cat "$rec"; printf 'mark %s\n' "$(v b$i)"; } | dd of="$rec.new" conv=fsync 2>/dev/null
    mv -f "$rec.new" "$rec"
    if ! git -C "$w" read-tree -m -u "$(v old$i)" "$(v new$i)"; then
      printf 'The stack stopped at %s: git couldn'"'"'t write its files (its line above says why). What was written stays; Rebase Stack again goes on from it.\n' "$w"
      exit 1
    fi
  fi
  i=$((i + 1))
done

i=1
while [ $i -le $n ]; do
  if [ -n "$(v new$i)" ]; then printf 'update refs/heads/%s %s %s\n' "$(v b$i)" "$(v new$i)" "$(v old$i)"; fi
  i=$((i + 1))
done >"$tmp/moves"
stillMine
if ! git update-ref --stdin <"$tmp/moves" 2>"$tmp/refsaid"; then
  stillMine
  atNewTips=yes
  i=1
  while [ $i -le $n ]; do
    if [ -n "$(v new$i)" ] && [ "$(refAt "$(v b$i)")" != "$(v new$i)" ]; then atNewTips=no; fi
    i=$((i + 1))
  done
  if [ "$atNewTips" = yes ]; then
    echo 'The stack'"'"'s branches are at their new tips already: its files stay.'
    push rebased
    exit 0
  fi
  if grep -q 'hook' "$tmp/refsaid"; then
    refs=$(cut -d ' ' -f 2 "$tmp/moves" | paste -s -d , - | sed 's/,/, /g')
    said=$(grep -v -e '^fatal: ' -e '^error: ' "$tmp/refsaid" | paste -s -d ' ' -)
    printf 'The stack'"'"'s branches didn'"'"'t move: the reference-transaction hook refused %s: %s. Its files stay rebased; Rebase Stack again goes on from them.\n' "$refs" "${said:-it said nothing}"
  else
    cat "$tmp/refsaid" >&2
    echo 'The stack'"'"'s branches didn'"'"'t move: one moved meanwhile (git said which above). Its files stay rebased; Rebase Stack again goes on from them.'
  fi
  exit 1
fi
push rebased
`
