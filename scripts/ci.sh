#!/usr/bin/env bash
# All of CI, in one place, so GitHub's runs and local runs run the same commands
# (panyam/ci-actions local-ci). The build job in .github/workflows/golang.yml sets up Go and runs
# `make ci-build`. `make ci` runs every group.
#
#   scripts/ci.sh build   the workflows check, go get ., go build -v ./..., go test
#   scripts/ci.sh all     every group
#
# Each step prints `ci: <step> start`, then `ci: <step> pass|FAIL, <details>`, with its output in
# $log_dir/<step>.log. A failed step doesn't stop the others; the script exits 1 at the end. The
# run ends with one `local-ci-summary:` line, also written to $GITHUB_STEP_SUMMARY on GitHub.
set -uo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
# A run from a git hook inherits GIT_DIR.
# shellcheck disable=SC2046
unset $(git rev-parse --local-env-vars)

groups_all=(build)
group=${1:-all}
case " all ${groups_all[*]} " in *" $group "*) ;; *) echo "usage: $0 [all|${groups_all[*]// /|}]" >&2; exit 2 ;; esac

log_dir=${LOCAL_CI_ARTIFACTS:-$(mktemp -d)}
mkdir -p "$log_dir"
failed=0 steps=0 failed_steps=()

# step <name> <command...>: runs it with its output in $log_dir/<name>.log, and prints one line.
step() {
  local name=$1 start=$SECONDS
  shift
  steps=$((steps + 1))
  echo "ci: $name start"
  if "$@" >"$log_dir/$name.log" 2>&1; then
    echo "ci: $name pass, $((SECONDS - start))s"
  else
    echo "ci: $name FAIL, $((SECONDS - start))s. Log: $log_dir/$name.log" >&2
    tail -20 "$log_dir/$name.log" | sed 's/^/  /' >&2
    # On GitHub the log folder goes away with the runner, so the whole log goes in the job output.
    [ -z "${GITHUB_ACTIONS:-}" ] || cat "$log_dir/$name.log" >&2
    failed=1
    failed_steps+=("$name")
  fi
}

group_build() {
  step check-workflows scripts/local-ci check-workflows
  step check-binaries scripts/local-ci check-binaries
  step deps go get .
  step build go build -v ./...
  step test go test
}

run_group() {
  case "$1" in
    build) group_build ;;
  esac
}

echo "ci: $group (logs in $log_dir)"
if [ "$group" = all ]; then
  for g in "${groups_all[@]}"; do run_group "$g"; done
else
  run_group "$group"
fi

# make ci leaves the tracked files as it found them.
dirty=$(git status --porcelain)
if [ -n "$dirty" ]; then
  echo "ci: the run left the tree dirty:" >&2
  echo "$dirty" | sed 's/^/  /' >&2
  failed=1
  failed_steps+=("clean-tree")
fi

go_pkgs=$(grep -cE '^ok[[:space:]]' "$log_dir"/test.log 2>/dev/null || true)
line="local-ci-summary: $group: $steps steps, ${go_pkgs:-0} Go test packages passed"
[ "$failed" = 0 ] || line="$line, FAILED: ${failed_steps[*]}"
echo "$line"
[ -z "${GITHUB_STEP_SUMMARY:-}" ] || echo "$line" >>"$GITHUB_STEP_SUMMARY"
exit "$failed"
