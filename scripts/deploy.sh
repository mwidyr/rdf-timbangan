#!/usr/bin/env bash
# Deploy / restart helper for the production stack (docker-compose.prod.yml).
#
#   ./scripts/deploy.sh pull    [service]   git pull, rebuild image(s), start     (normal update)
#   ./scripts/deploy.sh build   [service]   rebuild image(s) from the working tree, start
#                                           (use after updating the code by hand, no git pull)
#   ./scripts/deploy.sh restart [service]   NO build: just (re)start containers
#                                           (use after building by hand, or after editing .env)
#   ./scripts/deploy.sh status              show containers and the running commit
#   ./scripts/deploy.sh logs    [service]   follow logs (Ctrl+C to stop)
#
# [service] is one of: web, backend, db. Omit it to act on the whole stack.
# Frontend-only change -> "web". Backend-only change -> "backend". When unsure, omit it.
#
# Examples:
#   ./scripts/deploy.sh pull                 # update everything from git
#   ./scripts/deploy.sh pull web             # update only the frontend
#   ./scripts/deploy.sh build backend        # rebuild backend from local files
#   docker compose -f docker-compose.prod.yml build   # manual build ...
#   ./scripts/deploy.sh restart              # ... then just restart with the new images
set -euo pipefail

cd "$(dirname "$0")/.."

COMPOSE_FILES=(-f docker-compose.prod.yml)
# A per-server override (e.g. another port mapping) is picked up automatically when present.
if [[ -f docker-compose.override.yml ]]; then
  COMPOSE_FILES+=(-f docker-compose.override.yml)
fi
dc() { docker compose "${COMPOSE_FILES[@]}" "$@"; }

usage() { sed -n '2,24p' "$0" | sed 's/^# \{0,1\}//'; }
die() { echo "error: $*" >&2; exit 1; }

cmd="${1:-}"
service="${2:-}"
[[ -n "$cmd" ]] || { usage; exit 1; }

case "$service" in
  ""|web|backend|db) ;;
  *) die "unknown service '$service' (use: web, backend, db, or omit for all)" ;;
esac

require_env() {
  [[ -f .env ]] || die ".env not found. Run: cp .env.example .env  and fill in the values."
  if grep -qE '^(POSTGRES_PASSWORD|JWT_SECRET|ADMIN_PASSWORD)=change-me' .env; then
    die ".env still contains placeholder secrets (change-me...). Set real values first."
  fi
  # An empty value is as bad as a placeholder: the backend would fall back to its public development
  # JWT secret, and anyone could sign a login token.
  local var value
  for var in POSTGRES_PASSWORD JWT_SECRET; do
    value="$(grep -E "^${var}=" .env | tail -1 | cut -d= -f2- | tr -d '[:space:]"'"'"'')"
    [[ -n "$value" ]] || die "$var is missing or empty in .env. Set a real value first."
  done
}

show_commit() {
  if git rev-parse --verify -q HEAD >/dev/null; then
    echo "commit: $(git rev-parse --short HEAD) $(git log -1 --pretty=%s)"
  else
    echo "commit: (no commits yet)"
  fi
}

case "$cmd" in
  pull)
    require_env
    branch="$(git rev-parse --abbrev-ref HEAD)"
    if [[ -n "$(git status --porcelain --untracked-files=no)" ]]; then
      die "the working tree has local changes; commit or stash them first (or use 'build' to deploy them as-is)."
    fi
    echo ">> git pull --ff-only origin $branch"
    git pull --ff-only origin "$branch"
    show_commit
    echo ">> build + start ${service:-all services}"
    dc up -d --build ${service:+"$service"}
    dc ps
    ;;
  build)
    require_env
    show_commit
    echo ">> build + start ${service:-all services} (no git pull)"
    dc up -d --build ${service:+"$service"}
    dc ps
    ;;
  restart)
    require_env
    show_commit
    echo ">> restart ${service:-all services} without building (new images from a manual build are used)"
    dc up -d --no-build --force-recreate ${service:+"$service"}
    dc ps
    ;;
  status)
    show_commit
    dc ps
    ;;
  logs)
    dc logs -f --tail=100 ${service:+"$service"}
    ;;
  -h|--help|help)
    usage
    ;;
  *)
    usage
    exit 1
    ;;
esac
