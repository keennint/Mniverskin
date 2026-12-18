#!/bin/sh
# Safe release: sync with origin/main, run the full race suite, push with a one-shot token.
# Usage: GH_PAT=ghp_... scripts/push-safe.sh
set -eu
cd "$(dirname "$0")/.."

[ -z "$(git status --porcelain --untracked-files=no)" ] || { echo "working tree dirty - commit or stash first"; exit 1; }
git fetch origin
if [ -n "$(git rev-list HEAD..origin/main)" ]; then
  echo "remote is ahead - rebasing onto origin/main"
  git rebase origin/main
fi
echo "running go test -race ./..."
go test -race ./...
[ -n "${GH_PAT:-}" ] || { echo "set GH_PAT (a repo-scoped token) first"; exit 1; }
repo=$(git remote get-url origin | sed 's|^https://||; s|\.git$||')
git push "https://x-access-token:$GH_PAT@$repo.git" main
echo "pushed main to $repo - rotate GH_PAT, it is now in shell history/process table"
