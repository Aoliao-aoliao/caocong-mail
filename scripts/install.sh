#!/usr/bin/env bash
set -euo pipefail
umask 077

REPO_URL="${REPO_URL:-https://github.com/Aoliao-aoliao/caocong-mail.git}"
INSTALL_DIR="${INSTALL_DIR:-/opt/caocongmail}"
WEB_BIND_DEFAULT="${WEB_BIND_DEFAULT:-127.0.0.1:18080}"

need_cmd() {
  command -v "$1" >/dev/null 2>&1
}

generate_hex_32() {
  if need_cmd openssl; then
    openssl rand -hex 32
    return
  fi
  if need_cmd od; then
    od -An -N32 -tx1 /dev/urandom | tr -d ' \n'
    return
  fi
  echo "Cannot generate SENDCHANNEL_KEK_HEX: install openssl or coreutils (od)." >&2
  return 1
}

set_env_value() {
  local name="$1"
  local value="$2"
  if grep -q "^${name}=" .env; then
    sed -i "s|^${name}=.*|${name}=${value}|" .env
  else
    printf '\n%s=%s\n' "$name" "$value" >>.env
  fi
}

ensure_kek() {
  local allow_generate="$1"
  local current=""
  local generated=""
  current="$(sed -n 's/^SENDCHANNEL_KEK_HEX=//p' .env | tail -n 1 | tr -d '\r')"
  if [[ "$current" =~ ^[[:xdigit:]]{64}$ ]]; then
    return
  fi
  case "$current" in
    ""|replace-with-64-hex-characters|change-this-to-a-random-key)
      if [ "$allow_generate" != "true" ]; then
        echo "SENDCHANNEL_KEK_HEX is missing from the existing .env; refusing to invent a replacement key." >&2
        echo "Restore the original key, or generate one with 'openssl rand -hex 32' only if no encrypted secrets exist." >&2
        exit 1
      fi
      generated="$(generate_hex_32)"
      if [[ ! "$generated" =~ ^[[:xdigit:]]{64}$ ]]; then
        echo "Failed to generate a valid SENDCHANNEL_KEK_HEX." >&2
        exit 1
      fi
      set_env_value SENDCHANNEL_KEK_HEX "$generated"
      echo "Generated a random SENDCHANNEL_KEK_HEX and saved it in .env."
      ;;
    *)
      echo "Invalid SENDCHANNEL_KEK_HEX in .env; expected exactly 64 hexadecimal characters." >&2
      echo "Generate one with: openssl rand -hex 32" >&2
      exit 1
      ;;
  esac
}

if [ "$(id -u)" -ne 0 ]; then
  echo "Please run as root."
  exit 1
fi

if ! need_cmd docker; then
  echo "Docker Engine is required but is not installed." >&2
  echo "Install Docker from your operating system's trusted package repository, review its configuration, then run this installer again." >&2
  exit 1
fi

if ! docker compose version >/dev/null 2>&1; then
  echo "Docker Compose plugin is required. Please install docker-compose-plugin first."
  exit 1
fi

if ! need_cmd git; then
  echo "Installing Git..."
  if need_cmd apt-get; then
    apt-get update
    apt-get install -y git
  elif need_cmd yum; then
    yum install -y git
  else
    echo "Unsupported package manager. Install git manually."
    exit 1
  fi
fi

if [ -d "$INSTALL_DIR/.git" ]; then
  echo "Updating existing installation..."
  git -C "$INSTALL_DIR" pull --ff-only
else
  echo "Cloning repository..."
  mkdir -p "$(dirname "$INSTALL_DIR")"
  git clone "$REPO_URL" "$INSTALL_DIR"
fi

cd "$INSTALL_DIR"

created_env=false
if [ ! -f ".env" ]; then
  created_env=true
  cp .env.example .env
  jwt_secret="$(tr -dc 'A-Za-z0-9' </dev/urandom | head -c 48 || true)"
  db_password="$(tr -dc 'A-Za-z0-9' </dev/urandom | head -c 32 || true)"
  if [ "${#jwt_secret}" -ne 48 ] || [ "${#db_password}" -ne 32 ]; then
    echo "Failed to generate installation secrets from /dev/urandom." >&2
    exit 1
  fi
  set_env_value JWT_SECRET "$jwt_secret"
  set_env_value POSTGRES_PASSWORD "$db_password"
  set_env_value WEB_BIND "$WEB_BIND_DEFAULT"
  echo "Created .env. Edit it before production use:"
  echo "  $INSTALL_DIR/.env"
fi

ensure_kek "$created_env"
chmod 600 .env

chmod +x scripts/deploy.sh
./scripts/deploy.sh

echo
echo "Install complete."
echo "Project path: $INSTALL_DIR"
echo "Config file:  $INSTALL_DIR/.env"
echo
echo "Create admin user:"
echo "  cd $INSTALL_DIR"
echo '  read -r -s -p "New administrator password: " ADMIN_PASSWORD; echo'
echo "  export ADMIN_PASSWORD"
echo "  docker compose exec -e ADMIN_PASSWORD backend /app/seed"
echo "  unset ADMIN_PASSWORD"
echo "The password must have at least 12 characters and three character classes."
echo "If admin already exists, seed leaves that account unchanged."
echo
echo "If using BT/1Panel/Nginx reverse proxy, proxy to:"
echo "  http://127.0.0.1:18080"
