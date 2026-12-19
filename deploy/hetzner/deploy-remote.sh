#!/usr/bin/env bash
# Deploy Kotomi to the Hetzner VPS from your own machine, over SSH.
# It does what the CI deploy job does: the server checks out the commit and
# runs deploy/hetzner/deploy.sh (backup, rebuild, restart, wait for /healthz).
#
# Usage (from anywhere in the repo):
#   deploy/hetzner/deploy-remote.sh            # deploy origin/main
#   deploy/hetzner/deploy-remote.sh my-branch  # deploy a pushed branch, tag or commit
#
# Settings come from deploy/hetzner/remote.env (copy remote.env.example) or the
# environment:
#   HETZNER_HOST      server IP or hostname (required)
#   HETZNER_USER      SSH user (default: root)
#   HETZNER_APP_DIR   checkout on the server (default: /opt/kotomi)
#   HETZNER_SSH_KEY   path to a private key (default: your normal SSH keys)
#
# The server fetches from GitHub, so the ref must be pushed first.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
if [ -f "$here/remote.env" ]; then
  # shellcheck disable=SC1091
  . "$here/remote.env"
fi

: "${HETZNER_HOST:?set HETZNER_HOST (or create deploy/hetzner/remote.env)}"
user="${HETZNER_USER:-root}"
app_dir="${HETZNER_APP_DIR:-/opt/kotomi}"
ref="${1:-main}"

ssh_opts=(-o BatchMode=yes)
if [ -n "${HETZNER_SSH_KEY:-}" ]; then
  ssh_opts+=(-i "$HETZNER_SSH_KEY")
fi

# Resolve the ref to a commit on GitHub so the server deploys exactly that.
git -C "$here" fetch --quiet origin
if sha=$(git -C "$here" rev-parse --verify --quiet "origin/$ref^{commit}"); then
  :
elif sha=$(git -C "$here" rev-parse --verify --quiet "$ref^{commit}") &&
     git -C "$here" branch -r --contains "$sha" | grep -q .; then
  :
else
  echo "error: '$ref' is not on origin; push it first" >&2
  exit 1
fi

echo "Deploying $(git -C "$here" log -1 --format='%h %s' "$sha") to ${user}@${HETZNER_HOST}:${app_dir}"
if [ -z "${YES:-}" ] && [ -t 0 ]; then
  read -r -p "Continue? [y/N] " answer
  case "$answer" in y|Y|yes) ;; *) echo "aborted"; exit 1 ;; esac
fi

ssh "${ssh_opts[@]}" "${user}@${HETZNER_HOST}" \
  "set -e; cd '$app_dir'; git fetch --quiet origin '+refs/heads/*:refs/remotes/origin/*' --tags; git reset --hard '$sha'; deploy/hetzner/deploy.sh"
