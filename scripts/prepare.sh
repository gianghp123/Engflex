#!/usr/bin/env bash
# One-time local dev bootstrap: checks/installs tools, env files, deps, infra,
# migrations, OpenPronounce, and seed content so ./scripts/dev.sh can run.
#
# Usage: ./scripts/prepare.sh [--check-only] [--skip-system]
#                             [--skip-pronounce] [--skip-seed]
#   --check-only      report what is missing; change nothing
#   --skip-system     check tools but do not install them (no sudo)
#   --skip-pronounce  skip the OpenPronounce container build/warm-up
#   --skip-seed       skip `make seed-local`
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CHECK_ONLY=0
SKIP_SYSTEM=0
SKIP_PRONOUNCE=0
SKIP_SEED=0
FAILED=0
NEW_SHELL=0
WARNINGS=""
ENV_PROBLEMS=""
APT_UPDATED=0
DOCKER_CMD="docker"

usage() {
  sed -n '2,10p' "$0" | sed 's/^# \{0,1\}//'
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --check-only) CHECK_ONLY=1 ;;
    --skip-system) SKIP_SYSTEM=1 ;;
    --skip-pronounce) SKIP_PRONOUNCE=1 ;;
    --skip-seed) SKIP_SEED=1 ;;
    -h | --help) usage; exit 0 ;;
    *) echo "unknown option: $1" >&2; usage >&2; exit 2 ;;
  esac
  shift
done

section() { printf '\n== %s ==\n' "$1"; }
ok() { printf '  ok: %s\n' "$*"; }
info() { printf '  .. %s\n' "$*"; }
warn() {
  printf '  warning: %s\n' "$*" >&2
  WARNINGS="${WARNINGS}- $*"$'\n'
}
die() {
  printf '  error: %s\n' "$*" >&2
  exit 1
}
missing_tool() { # name hint
  if [[ "$CHECK_ONLY" = 1 ]]; then
    printf '  missing: %s — %s\n' "$1" "$2"
    FAILED=1
  else
    die "$1 is missing; $2"
  fi
}

extract_version() {
  awk 'match($0, /[0-9]+\.[0-9]+(\.[0-9]+)?/) { print substr($0, RSTART, RLENGTH); exit }'
}

version_ge() { # $1 >= $2
  awk -v a="$1" -v b="$2" 'BEGIN {
    na = split(a, A, "."); nb = split(b, B, ".");
    n = (na > nb) ? na : nb;
    for (i = 1; i <= n; i++) {
      x = (i <= na) ? A[i] + 0 : 0;
      y = (i <= nb) ? B[i] + 0 : 0;
      if (x > y) exit 0;
      if (x < y) exit 1;
    }
    exit 0;
  }'
}

OS="$(uname -s)"
PKG=""
SUDO=""
if [[ "$(id -u)" -ne 0 ]] && command -v sudo >/dev/null 2>&1; then
  SUDO="sudo"
fi
USER_NAME="$(id -un)"

# Make freshly installed tools usable in this same run.
export PATH="/usr/local/go/bin:$HOME/.local/bin:$HOME/go/bin:${PNPM_HOME:-$HOME/.local/share/pnpm}:$PATH"
if [[ "$OS" = "Darwin" ]]; then
  if [[ -x /opt/homebrew/bin/brew ]]; then
    eval "$(/opt/homebrew/bin/brew shellenv)"
  elif [[ -x /usr/local/bin/brew ]]; then
    eval "$(/usr/local/bin/brew shellenv)"
  elif [[ -x /home/linuxbrew/.linuxbrew/bin/brew ]]; then
    eval "$(/home/linuxbrew/.linuxbrew/bin/brew shellenv)"
  fi
fi

detect_pkg() {
  if [[ "$OS" = "Darwin" ]]; then
    PKG="brew"
  elif command -v apt-get >/dev/null 2>&1; then
    PKG="apt"
  elif command -v dnf >/dev/null 2>&1; then
    PKG="dnf"
  elif command -v pacman >/dev/null 2>&1; then
    PKG="pacman"
  fi
}
detect_pkg

require_sudo() {
  [[ -z "$SUDO" ]] && return 0
  if ! "$SUDO" -n true 2>/dev/null; then
    if [[ -t 0 ]]; then
      "$SUDO" -v || die "sudo authentication failed"
    else
      die "sudo is required to $1 (non-interactive shell); install it manually and re-run"
    fi
  fi
}

run_root() {
  if [[ -n "$SUDO" ]]; then "$SUDO" "$@"; else "$@"; fi
}

pkg_install() {
  case "$PKG" in
    brew) brew install "$@" ;;
    apt)
      require_sudo "install $*"
      if [[ "$APT_UPDATED" = "0" ]]; then
        run_root apt-get update -y
        APT_UPDATED=1
      fi
      run_root env DEBIAN_FRONTEND=noninteractive apt-get install -y "$@" ;;
    dnf)
      require_sudo "install $*"
      run_root dnf install -y "$@" ;;
    pacman)
      require_sudo "install $*"
      run_root pacman -Sy --noconfirm "$@" ;;
    *) die "no supported package manager found; install manually: $*" ;;
  esac
}

ensure_brew() {
  command -v brew >/dev/null 2>&1 && return 0
  info "installing Homebrew"
  NONINTERACTIVE=1 /bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)" ||
    die "Homebrew install failed"
  if [[ -x /opt/homebrew/bin/brew ]]; then
    eval "$(/opt/homebrew/bin/brew shellenv)"
  elif [[ -x /usr/local/bin/brew ]]; then
    eval "$(/usr/local/bin/brew shellenv)"
  fi
  command -v brew >/dev/null 2>&1 || die "Homebrew installed but brew is not on PATH; open a new terminal and re-run"
}

ensure_curl() {
  command -v curl >/dev/null 2>&1 && return 0
  if [[ "$CHECK_ONLY" = 1 || "$SKIP_SYSTEM" = 1 || "$OS" = "Darwin" ]]; then
    missing_tool curl "install curl"
    return 0
  fi
  pkg_install curl || die "curl install failed"
}

ensure_make() {
  if command -v make >/dev/null 2>&1; then
    ok "make"
    return 0
  fi
  if [[ "$CHECK_ONLY" = 1 || "$SKIP_SYSTEM" = 1 || "$OS" = "Darwin" ]]; then
    if [[ "$OS" = "Darwin" ]]; then
      missing_tool make "install Xcode Command Line Tools: xcode-select --install"
    else
      missing_tool make "install make (e.g. sudo apt-get install -y make)"
    fi
    return 0
  fi
  info "installing make"
  pkg_install make || die "make install failed"
  command -v make >/dev/null 2>&1 || die "make install failed"
  ok "make"
}

ensure_tmux() {
  if command -v tmux >/dev/null 2>&1; then
    ok "tmux $(tmux -V | extract_version)"
    return 0
  fi
  if [[ "$CHECK_ONLY" = 1 || "$SKIP_SYSTEM" = 1 ]]; then
    missing_tool tmux "install tmux (brew install tmux / sudo apt-get install -y tmux)"
    return 0
  fi
  info "installing tmux"
  pkg_install tmux || die "tmux install failed"
  command -v tmux >/dev/null 2>&1 || die "tmux install failed"
  ok "tmux $(tmux -V | extract_version)"
}

ensure_python3() {
  if command -v python3 >/dev/null 2>&1; then
    ok "python3 $(python3 --version 2>&1 | extract_version)"
    return 0
  fi
  if [[ "$CHECK_ONLY" = 1 || "$SKIP_SYSTEM" = 1 ]]; then
    missing_tool python3 "install Python 3 (brew install python / sudo apt-get install -y python3)"
    return 0
  fi
  info "installing python3"
  if [[ "$PKG" = "brew" ]]; then
    pkg_install python || die "python3 install failed"
  else
    pkg_install python3 || die "python3 install failed"
  fi
  command -v python3 >/dev/null 2>&1 || die "python3 install failed"
  ok "python3 $(python3 --version 2>&1 | extract_version)"
}

compose_api() {
  # shellcheck disable=SC2086  # DOCKER_CMD may be "sudo docker"
  (cd "$ROOT/apps/api" && $DOCKER_CMD compose "$@")
}

ensure_docker() {
  if [[ "$CHECK_ONLY" = 1 ]]; then
    if command -v docker >/dev/null 2>&1; then
      if docker compose version >/dev/null 2>&1; then
        ok "docker $(docker --version | extract_version), compose $(docker compose version | extract_version)"
      else
        missing_tool "docker compose" "install the Docker Compose v2 plugin"
      fi
    else
      missing_tool docker "install Docker (macOS: brew install --cask docker; Linux: https://get.docker.com)"
    fi
    return 0
  fi

  if ! command -v docker >/dev/null 2>&1; then
    if [[ "$SKIP_SYSTEM" = 1 ]]; then
      missing_tool docker "install Docker (macOS: brew install --cask docker; Linux: https://get.docker.com)"
      return 0
    fi
    info "installing Docker"
    if [[ "$PKG" = "brew" ]]; then
      brew install --cask docker || die "Docker install failed"
    else
      local tmp
      tmp="$(mktemp)"
      curl -fsSL https://get.docker.com -o "$tmp" || die "failed to download Docker install script"
      require_sudo "install Docker"
      run_root sh "$tmp" || {
        rm -f "$tmp"
        die "Docker install failed"
      }
      rm -f "$tmp"
      if command -v systemctl >/dev/null 2>&1; then
        run_root systemctl enable --now docker || true
      fi
    fi
    if ! command -v docker >/dev/null 2>&1 && [[ -x /Applications/Docker.app/Contents/Resources/bin/docker ]]; then
      export PATH="/Applications/Docker.app/Contents/Resources/bin:$PATH"
    fi
    command -v docker >/dev/null 2>&1 || die "Docker installed but docker is not on PATH; open a new terminal and re-run"
  fi

  if ! docker compose version >/dev/null 2>&1 && ! ([[ -n "$SUDO" ]] && "$SUDO" docker compose version >/dev/null 2>&1); then
    if [[ "$SKIP_SYSTEM" = 1 ]]; then
      missing_tool "docker compose" "install the Docker Compose v2 plugin"
      return 0
    fi
    info "installing Docker Compose plugin"
    case "$PKG" in
      brew) brew install docker-compose || die "docker compose install failed" ;;
      apt) pkg_install docker-compose-plugin || pkg_install docker-compose-v2 || die "docker compose install failed" ;;
      *) pkg_install docker-compose-plugin || die "docker compose install failed" ;;
    esac
  fi

  # Ensure the daemon is reachable.
  if ! docker info >/dev/null 2>&1; then
    if [[ "$OS" = "Darwin" ]]; then
      if [[ "$SKIP_SYSTEM" != 1 ]]; then
        info "starting Docker Desktop"
        open -a Docker >/dev/null 2>&1 || true
      fi
      local i=0
      while [[ $i -lt 120 ]]; do
        docker info >/dev/null 2>&1 && break
        sleep 1
        i=$((i + 1))
      done
    elif [[ "$SKIP_SYSTEM" != 1 ]] && command -v systemctl >/dev/null 2>&1; then
      require_sudo "start Docker"
      run_root systemctl start docker || true
    fi
  fi

  if docker info >/dev/null 2>&1; then
    DOCKER_CMD="docker"
    ok "docker $(docker --version | extract_version), compose $(docker compose version | extract_version)"
    return 0
  fi

  if [[ "$SKIP_SYSTEM" != 1 && "$OS" != "Darwin" && -n "$SUDO" ]] && "$SUDO" docker info >/dev/null 2>&1; then
    local in_group=0
    if command -v getent >/dev/null 2>&1 && getent group docker >/dev/null 2>&1; then
      if getent group docker | cut -d: -f4 | tr ',' '\n' | grep -qx "$USER_NAME"; then
        in_group=1
      else
        require_sudo "add $USER_NAME to the docker group"
        run_root usermod -aG docker "$USER_NAME" || true
        in_group=1
      fi
    fi
    if [[ "$in_group" = "1" && "${PREPARE_REEXEC:-0}" != "1" ]] && command -v sg >/dev/null 2>&1; then
      info "re-entering with docker group membership"
      local cmd
      printf -v cmd '%q ' "$0" "$@"
      export PREPARE_REEXEC=1
      exec sg docker -c "$cmd"
    fi
    DOCKER_CMD="$SUDO docker"
    warn "Docker needs sudo in this session; log out and back in before ./scripts/dev.sh so docker works without sudo"
    return 0
  fi

  die "Docker daemon is not reachable; start Docker and re-run"
}

GO_MIN="$(awk '$1 == "go" { print $2; exit }' "$ROOT/apps/api/go.mod")"

ensure_go() {
  if command -v go >/dev/null 2>&1; then
    local v
    v="$(go version | extract_version)"
    if version_ge "$v" "$GO_MIN"; then
      ok "go $v"
      return 0
    fi
    if version_ge "$v" "1.21"; then
      export GOTOOLCHAIN=auto
      info "go $v will fetch toolchain go$GO_MIN automatically (GOTOOLCHAIN=auto)"
      return 0
    fi
    info "go $v is too old (need >= $GO_MIN)"
  fi
  if [[ "$CHECK_ONLY" = 1 || "$SKIP_SYSTEM" = 1 ]]; then
    missing_tool "go >= $GO_MIN" "install Go $GO_MIN (https://go.dev/dl/ or brew install go)"
    return 0
  fi
  case "$PKG" in
    brew)
      info "installing Go"
      brew install go || die "Go install failed"
      ;;
    *)
      local arch tarball tmp
      case "$(uname -m)" in
        x86_64) arch=amd64 ;;
        aarch64 | arm64) arch=arm64 ;;
        *) die "unsupported architecture $(uname -m) for Go install" ;;
      esac
      tarball="go${GO_MIN}.linux-${arch}.tar.gz"
      tmp="$(mktemp -d)"
      info "downloading Go $GO_MIN ($arch)"
      curl -fsSL "https://go.dev/dl/${tarball}" -o "$tmp/$tarball" || die "Go download failed"
      require_sudo "install Go to /usr/local/go"
      run_root rm -rf /usr/local/go
      run_root tar -C /usr/local -xzf "$tmp/$tarball" || die "Go extract failed"
      rm -rf "$tmp"
      run_root ln -sf /usr/local/go/bin/go /usr/local/bin/go
      run_root ln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt
      ;;
  esac
  export PATH="/usr/local/go/bin:$PATH"
  command -v go >/dev/null 2>&1 || die "go installed but not on PATH; open a new terminal and re-run"
  local nv
  nv="$(go version | extract_version)"
  version_ge "$nv" "$GO_MIN" || die "go $nv is still older than $GO_MIN"
  ok "go $nv"
}

ensure_uv() {
  if command -v uv >/dev/null 2>&1; then
    ok "uv $(uv --version | extract_version)"
    return 0
  fi
  if [[ "$CHECK_ONLY" = 1 || "$SKIP_SYSTEM" = 1 ]]; then
    missing_tool uv "install uv: curl -LsSf https://astral.sh/uv/install.sh | sh"
    return 0
  fi
  info "installing uv"
  curl -LsSf https://astral.sh/uv/install.sh | sh || die "uv install failed"
  export PATH="$HOME/.local/bin:$PATH"
  command -v uv >/dev/null 2>&1 || die "uv installed but not on PATH; open a new terminal and re-run"
  NEW_SHELL=1
  ok "uv $(uv --version | extract_version)"
}

ensure_node() {
  if command -v node >/dev/null 2>&1; then
    local v
    v="$(node -v | sed 's/^v//')"
    if [[ "${v%%.*}" -ge 20 ]]; then
      ok "node $v"
      return 0
    fi
    info "node $v is too old (need >= 20)"
  fi
  if [[ "$CHECK_ONLY" = 1 || "$SKIP_SYSTEM" = 1 ]]; then
    missing_tool "node >= 20" "install Node.js >= 20 (https://nodejs.org/ or brew install node)"
    return 0
  fi
  info "installing Node.js 22"
  if [[ "$PKG" = "brew" ]]; then
    brew install node || die "node install failed"
  else
    local arch tarball tmp
    case "$(uname -m)" in
      x86_64) arch=x64 ;;
      aarch64 | arm64) arch=arm64 ;;
      *) die "unsupported architecture $(uname -m) for Node install" ;;
    esac
    tmp="$(mktemp -d)"
    curl -fsSL "https://nodejs.org/dist/latest-v22.x/SHASUMS256.txt" -o "$tmp/SHASUMS256.txt" ||
      die "Node version lookup failed"
    tarball="$(awk -v suffix="linux-${arch}.tar.xz" \
      'length($2) >= length(suffix) && substr($2, length($2) - length(suffix) + 1) == suffix { print $2; exit }' \
      "$tmp/SHASUMS256.txt")"
    [[ -n "$tarball" ]] || die "could not resolve Node tarball for linux-$arch"
    curl -fsSL "https://nodejs.org/dist/latest-v22.x/$tarball" -o "$tmp/$tarball" || die "Node download failed"
    require_sudo "install Node to /usr/local"
    run_root tar -xJf "$tmp/$tarball" -C /usr/local --strip-components=1 --no-same-owner || die "Node extract failed"
    rm -rf "$tmp"
  fi
  command -v node >/dev/null 2>&1 || die "node install failed"
  local nv
  nv="$(node -v | sed 's/^v//')"
  [[ "${nv%%.*}" -ge 20 ]] || die "node $nv is still older than 20"
  ok "node $nv"
}

ensure_pnpm() {
  if command -v pnpm >/dev/null 2>&1; then
    local v
    v="$(pnpm --version 2>/dev/null || true)"
    if [[ -n "$v" ]] && version_ge "$v" "9"; then
      ok "pnpm $v"
      return 0
    fi
    info "pnpm ${v:-unknown} is too old (need >= 9)"
  fi
  if [[ "$CHECK_ONLY" = 1 || "$SKIP_SYSTEM" = 1 ]]; then
    missing_tool "pnpm >= 9" "install pnpm: curl -fsSL https://get.pnpm.io/install.sh | sh -"
    return 0
  fi
  info "installing pnpm"
  curl -fsSL https://get.pnpm.io/install.sh | sh - || die "pnpm install failed"
  export PNPM_HOME="${PNPM_HOME:-$HOME/.local/share/pnpm}"
  export PATH="$PNPM_HOME:$PATH"
  command -v pnpm >/dev/null 2>&1 || die "pnpm installed but not on PATH; open a new terminal and re-run"
  NEW_SHELL=1
  ok "pnpm $(pnpm --version)"
}

ensure_goose() {
  if command -v goose >/dev/null 2>&1; then
    ok "goose $(goose -version 2>&1 | extract_version)"
    return 0
  fi
  if [[ "$CHECK_ONLY" = 1 || "$SKIP_SYSTEM" = 1 ]]; then
    missing_tool goose "install goose: go install github.com/pressly/goose/v3/cmd/goose@latest"
    return 0
  fi
  info "installing goose"
  local go_bin
  go_bin="$(go env GOPATH)/bin"
  export PATH="$go_bin:$PATH"
  export GOTOOLCHAIN="${GOTOOLCHAIN:-auto}"
  go install github.com/pressly/goose/v3/cmd/goose@latest || die "goose install failed"
  local linked=0
  if [[ -w /usr/local/bin ]]; then
    ln -sf "$go_bin/goose" /usr/local/bin/goose && linked=1
  elif [[ -n "$SUDO" ]]; then
    "$SUDO" -n ln -sf "$go_bin/goose" /usr/local/bin/goose 2>/dev/null && linked=1
  fi
  command -v goose >/dev/null 2>&1 || die "goose installed but not on PATH (add $go_bin to PATH)"
  if [[ "$linked" = "0" ]]; then
    warn "goose lives in $go_bin — add that directory to PATH for new shells"
  fi
  ok "goose $(goose -version 2>&1 | extract_version)"
}

ensure_system_tools() {
  section "System tools"
  ensure_curl
  ensure_make
  ensure_tmux
  ensure_python3
  ensure_docker
  ensure_go
  ensure_uv
  ensure_node
  ensure_pnpm
  ensure_goose
}

# ---------------------------------------------------------------- env files

# Read KEY from a .env file (last occurrence wins, quotes stripped).
env_get() {
  local file="$1" key="$2" line val
  [[ -f "$file" ]] || return 1
  line="$(grep -E "^[[:space:]]*(export[[:space:]]+)?${key}=" "$file" | tail -n 1 || true)"
  [[ -n "$line" ]] || return 1
  val="${line#*=}"
  val="${val%$'\r'}"
  val="${val%\"}"
  val="${val#\"}"
  val="${val%\'}"
  val="${val#\'}"
  printf '%s' "$val"
}

env_require_any() { # file label key...
  local file="$1" label="$2"
  shift 2
  local key val found=0
  for key in "$@"; do
    if val="$(env_get "$file" "$key")" && [[ -n "$val" ]]; then
      found=1
      break
    fi
  done
  if [[ "$found" = "0" ]]; then
    ENV_PROBLEMS="${ENV_PROBLEMS}  - ${label} is empty in ${file#"$ROOT"/}"$'\n'
  fi
}

prepare_env_file() { # target example
  local target="$1" example="$2"
  if [[ -f "$target" ]]; then
    ok "found ${target#"$ROOT"/}"
    return 0
  fi
  if [[ "$CHECK_ONLY" = 1 ]]; then
    printf '  missing: %s — copy %s to %s and fill in values\n' \
      "${target#"$ROOT"/}" "${example#"$ROOT"/}" "${target#"$ROOT"/}"
    FAILED=1
    return 0
  fi
  cp "$example" "$target"
  info "created ${target#"$ROOT"/} from ${example#"$ROOT"/} — fill in required values"
}

check_env_files() {
  section "Environment files"
  local api_env="$ROOT/apps/api/.env"
  local voice_env="$ROOT/apps/voice/.env"
  local web_env=""
  if [[ -f "$ROOT/apps/web/.env.local" ]]; then
    web_env="$ROOT/apps/web/.env.local"
  elif [[ -f "$ROOT/apps/web/.env" ]]; then
    web_env="$ROOT/apps/web/.env"
  else
    web_env="$ROOT/apps/web/.env.local"
  fi

  prepare_env_file "$api_env" "$ROOT/apps/api/.env.example"
  prepare_env_file "$voice_env" "$ROOT/apps/voice/.env.example"
  prepare_env_file "$web_env" "$ROOT/apps/web/.env.example"

  local key
  for key in CLERK_SECRET_KEY LLM_API_KEY VOICE_INTERNAL_SECRET SEPAY_WEBHOOK_SECRET \
    DB_USER DB_PASSWORD DB_NAME DB_PORT MINIO_ROOT_USER MINIO_ROOT_PASSWORD; do
    env_require_any "$api_env" "$key" "$key"
  done
  env_require_any "$voice_env" "STT_API_KEY (or DEEPGRAM_API_KEY)" STT_API_KEY DEEPGRAM_API_KEY
  env_require_any "$voice_env" "TTS_API_KEY" TTS_API_KEY
  env_require_any "$voice_env" "LLM_API_KEY (or OPENAI_API_KEY)" LLM_API_KEY OPENAI_API_KEY
  env_require_any "$voice_env" "INTERNAL_SECRET" INTERNAL_SECRET
  env_require_any "$web_env" "VITE_CLERK_PUBLISHABLE_KEY" VITE_CLERK_PUBLISHABLE_KEY
  env_require_any "$web_env" "CLERK_SECRET_KEY" CLERK_SECRET_KEY

  if [[ -n "$ENV_PROBLEMS" ]]; then
    printf '\nRequired env values are missing:\n%s' "$ENV_PROBLEMS" >&2
    if [[ "$CHECK_ONLY" = 1 ]]; then
      FAILED=1
    else
      die "fill these in (or place the env files you were given), then re-run ./scripts/prepare.sh"
    fi
  else
    ok "required env keys present"
  fi

  local api_secret voice_secret
  api_secret="$(env_get "$api_env" VOICE_INTERNAL_SECRET || true)"
  voice_secret="$(env_get "$voice_env" INTERNAL_SECRET || true)"
  if [[ -n "$api_secret" && -n "$voice_secret" && "$api_secret" != "$voice_secret" ]]; then
    warn "VOICE_INTERNAL_SECRET (api) and INTERNAL_SECRET (voice) differ; voice callbacks will be rejected"
  fi
}

# ------------------------------------------------------------ project setup

install_workspace_deps() {
  section "Workspace dependencies"
  info "pnpm install"
  (cd "$ROOT" && pnpm install) || die "pnpm install failed"
  ok "web workspace dependencies installed"
  info "uv sync (apps/voice)"
  (cd "$ROOT/apps/voice" && uv sync) || die "uv sync failed"
  ok "voice Python environment synced"
}

start_infra() {
  section "Local infrastructure"
  info "starting postgres, redis, minio"
  compose_api up -d postgres redis minio minio-init || die "docker compose up failed"

  local db_user db_name
  db_user="$(env_get "$ROOT/apps/api/.env" DB_USER || printf 'postgres')"
  db_name="$(env_get "$ROOT/apps/api/.env" DB_NAME || printf 'engflex')"
  local waited=0
  while ! compose_api exec -T postgres pg_isready -U "$db_user" -d "$db_name" >/dev/null 2>&1; do
    if [[ $waited -ge 60 ]]; then
      die "postgres did not become ready within 60s (check: docker logs engflex_postgres)"
    fi
    sleep 1
    waited=$((waited + 1))
  done
  ok "postgres ready"

  info "applying database migrations"
  make -C "$ROOT/apps/api" migration-up || die "database migrations failed"
  ok "migrations applied"

  # shellcheck disable=SC2086  # DOCKER_CMD may be "sudo docker"
  if $DOCKER_CMD network inspect coolify >/dev/null 2>&1; then
    ok "docker network 'coolify' present"
  else
    # shellcheck disable=SC2086
    $DOCKER_CMD network create coolify >/dev/null || die "failed to create docker network 'coolify'"
    info "created docker network 'coolify'"
  fi
}

start_pronounce() {
  if [[ "$SKIP_PRONOUNCE" = 1 ]]; then
    info "skipping OpenPronounce (--skip-pronounce)"
    return 0
  fi
  section "Pronunciation model host (OpenPronounce)"
  info "starting openpronounce (first run builds a ~5 GB image; may take several minutes)"
  compose_api up -d openpronounce || die "openpronounce failed to start"
  local pronounce_url health waited=0
  pronounce_url="$(env_get "$ROOT/apps/api/.env" PRONOUNCE_SERVICE_URL || printf 'http://localhost:8001')"
  health="${pronounce_url%/}/health"
  until curl -fsS --max-time 2 "$health" >/dev/null 2>&1; do
    if [[ $waited -ge 180 ]]; then
      die "openpronounce not healthy at $health after 180s (check: docker logs engflex_openpronounce)"
    fi
    sleep 1
    waited=$((waited + 1))
  done
  ok "openpronounce healthy"
  info "warming pronunciation models (~20 s)"
  if ! make -C "$ROOT/apps/api" pronounce-warm; then
    warn "pronounce warm failed; the first scoring request will load models lazily"
  fi
}

seed_content() {
  if [[ "$SKIP_SEED" = 1 ]]; then
    info "skipping content seed (--skip-seed)"
    return 0
  fi
  section "Content seed"
  local rc=0
  info "finding a local seed package (seed/ or seed.zip), else MinIO fallback"
  (
    cd "$ROOT/apps/api"
    uv run --with minio --with python-dotenv --with "psycopg[binary]" \
      --with requests --with pillow --with mutagen \
      scripts/seed_local_package.py --apply --fallback-minio
  ) || rc=$?
  if [[ "$rc" = "0" ]]; then
    ok "content seeded"
  elif [[ "$rc" = "3" ]]; then
    warn "no seed bundle found — place ./seed/ or ./seed.zip at the repo root (or set SEED_SOURCE), then re-run ./scripts/prepare.sh"
  else
    die "seed failed (exit $rc)"
  fi
}

print_summary() {
  printf '\n'
  if [[ -n "$WARNINGS" ]]; then
    printf 'Warnings:\n%s' "$WARNINGS"
  fi
  if [[ "$NEW_SHELL" = 1 ]]; then
    printf 'Open a new terminal before ./scripts/dev.sh so newly installed tools are on PATH.\n'
  fi
  if [[ "$CHECK_ONLY" = 1 ]]; then
    if [[ "$FAILED" != "0" ]]; then
      printf 'Some prerequisites are missing (see above). Run ./scripts/prepare.sh to install them.\n'
      exit 1
    fi
    printf 'All prerequisites present.\n'
    return 0
  fi
  printf 'Prepare complete. Next: ./scripts/dev.sh\n'
}

main() {
  check_env_files

  if [[ "$CHECK_ONLY" = 0 && "$SKIP_SYSTEM" = 0 && "$OS" = "Darwin" ]]; then
    ensure_brew
  elif [[ "$CHECK_ONLY" = 0 && "$SKIP_SYSTEM" = 0 && -z "$PKG" ]]; then
    die "no supported package manager found (need apt-get, dnf, pacman, or Homebrew); install prerequisites manually"
  fi

  ensure_system_tools

  if [[ "$CHECK_ONLY" = 1 ]]; then
    print_summary
    return 0
  fi

  install_workspace_deps
  start_infra
  start_pronounce
  seed_content
  print_summary
}

main "$@"
