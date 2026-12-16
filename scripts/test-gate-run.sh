#!/usr/bin/env bash
# Usage: test-gate-run.sh — self-test of gate-run.sh against a throwaway repository and its bare origin.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HOME="$tmp/home" GATE_LOCK="$tmp/lock" GATE_LOG_DIR="$tmp/logs"
export GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
unset GATE_LOCK_HELD
mkdir -p "$HOME"
gr="$here/gate-run.sh"

fails=0
ok() { echo "ok   - $1"; }
bad() { echo "FAIL - $1"; fails=$((fails + 1)); }
expect() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (expected '$2', got '$3')"; fi; }
run() { out=$("$@" 2>"$tmp/err") && rc=0 || rc=$?; }

git init -q --bare -b master "$tmp/origin.git"
git clone -q "$tmp/origin.git" "$tmp/repo" 2>/dev/null
cd "$tmp/repo"
git checkout -q -b master
printf '#!/usr/bin/env bash\necho "gate ran $*"\necho "held=${GATE_LOCK_HELD:-none}"\n' > gate.sh
printf 'exit "$(cat exit-code)"\n' >> gate.sh
chmod +x gate.sh
echo 0 > exit-code
git add -A && git commit -q -m init && git push -q origin master

git checkout -q -b behind && git commit -q --allow-empty -m behind && git push -q origin behind
git checkout -q master && git commit -q --allow-empty -m ahead && git push -q origin master
git checkout -q -b passing master && git commit -q --allow-empty -m pass && git push -q origin passing
git checkout -q -b failing master && echo 3 > exit-code && git commit -q -am fail && git push -q origin failing
git checkout -q -b self-locking master
printf 'if false; then scripts/gate-lock.sh make heavy; fi\n' >> gate.sh
git commit -q -am self-locking && git push -q origin self-locking
git checkout -q master

run "$gr" "$tmp/repo" passing
expect "a passing gate exits 0" 0 "$rc"
log=$(sed -E 's/.* log=([^ ]+) .*/\1/' <<< "$out")
[ -f "$log" ] && ok "the log is kept" || bad "the log is kept ($out)"
case "$log" in
  "$tmp/logs/"*) ok "the log is under GATE_LOG_DIR" ;;
  *) bad "the log is under GATE_LOG_DIR ($log)" ;;
esac
grep -q "gate ran" "$log" && ok "the log holds the gate's output" || bad "the log holds the gate's output"
want=$(shasum -a 256 "$log" | cut -d' ' -f1)
expect "the printed hash is the log's" "$want" "$(sed -E 's/.* sha256=([0-9a-f]+)$/\1/' <<< "$out")"
grep -Eq '^held=[0-9]+$' "$log" && ok "a gate that takes no lock itself runs under the lock" \
  || bad "a gate that takes no lock itself runs under the lock"
expect "the worktree is removed" 1 "$(git -C "$tmp/repo" worktree list | wc -l | tr -d ' ')"

run "$gr" "$tmp/repo" failing
expect "a failing gate's exit code is passed on" 3 "$rc"
grep -q 'exit=3' <<< "$out" && ok "the summary names the exit code" || bad "the summary names the exit code"

run "$gr" "$tmp/repo" behind
expect "a branch without current master is refused" 1 "$rc"
grep -q "merge master first" "$tmp/err" && ok "the refusal says to merge master" \
  || bad "the refusal says to merge master"

run "$gr" "$tmp/repo" passing --quick
expect "--quick exits with the gate's code" 0 "$rc"
log=$(sed -E 's/.* log=([^ ]+) .*/\1/' <<< "$out")
grep -q "gate ran --quick" "$log" && ok "--quick runs gate.sh --quick" || bad "--quick runs gate.sh --quick"
grep -q ' quick ' <<< "$out" && ok "the summary marks a quick run" || bad "the summary marks a quick run"
grep -q '^held=none$' "$log" && ok "--quick takes no lock" || bad "--quick takes no lock"

run "$gr" "$tmp/repo" self-locking
expect "a self-locking gate exits with its code" 0 "$rc"
log=$(sed -E 's/.* log=([^ ]+) .*/\1/' <<< "$out")
grep -q '^held=none$' "$log" && ok "a gate that takes the lock itself is not wrapped again" \
  || bad "a gate that takes the lock itself is not wrapped again"

run "$gr" "$tmp/repo" missing
expect "an unknown branch is refused" 1 "$rc"

run "$gr" "$tmp/repo"
expect "a missing branch argument is a usage error" 64 "$rc"

if [ "$fails" -eq 0 ]; then echo "all passed"; else echo "$fails failed"; exit 1; fi
