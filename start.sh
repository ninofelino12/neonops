#!/bin/bash
# Start NeonOps server

cd "$(dirname "$0")"

# Load .env if exists
if [ -f .env ]; then
  set -a
  source .env
  set +a
fi

export PORT="${PORT:-3000}"
export DATABASE_URL="${DATABASE_URL:-}"

echo "Starting NeonOps on port $PORT"
if [ -n "$DATABASE_URL" ]; then
  echo "Database: configured"
else
  echo "Database: not configured"
fi

./neonops
