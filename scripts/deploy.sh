#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

if [ ! -f ".env" ]; then
  echo "Missing .env. Create .env in project root first."
  echo "Required at least: JWT_SECRET, SENDCHANNEL_KEK_HEX, FRONTEND_URL, MAIL_SERVER_HOSTNAME"
  exit 1
fi

kek_value="$(sed -n 's/^SENDCHANNEL_KEK_HEX=//p' .env | tail -n 1 | tr -d '\r')"
if [[ ! "$kek_value" =~ ^[[:xdigit:]]{64}$ ]]; then
  echo "Invalid SENDCHANNEL_KEK_HEX in .env; expected exactly 64 hexadecimal characters." >&2
  echo "Generate one once with: openssl rand -hex 32" >&2
  exit 1
fi
unset kek_value

echo "Checking Docker Compose config..."
docker compose config --quiet

echo "Building and starting services..."
docker compose up -d --build

echo "Pruning old images..."
docker image prune -f >/dev/null 2>&1 || true

echo "Service status:"
docker compose ps

echo "Deploy complete."
