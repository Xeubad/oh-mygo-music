#!/bin/sh
set -eu

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
INSTALL_DIR="${INSTALL_DIR:-$SCRIPT_DIR}"
CONTROL_DIR="${SHARE_UPDATE_DIR:-$INSTALL_DIR/control}"
REQUEST_DIR="$CONTROL_DIR/request"
PROCESSING_DIR="$CONTROL_DIR/processing"
STATUS_FILE="$CONTROL_DIR/status.json"
ENV_FILE="$INSTALL_DIR/.env"
CONTAINER_NAME="oh-mygo-share-server"
IMAGE_REPO="ghcr.io/xeubad/oh-mygo-music-share-server"
HEALTH_TIMEOUT="${SHARE_UPDATE_HEALTH_TIMEOUT:-60}"

log() {
  printf '[%s] %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"
}

if [ ! -d "$CONTROL_DIR" ] || [ ! -f "$ENV_FILE" ]; then
  log "missing control directory or .env in $INSTALL_DIR"
  exit 1
fi

lock_dir="$CONTROL_DIR/.updater.lock"
if ! mkdir "$lock_dir" 2>/dev/null; then
  log "another update is already running"
  exit 0
fi
cleanup() {
  rmdir "$lock_dir" 2>/dev/null || true
  rm -rf "$PROCESSING_DIR" 2>/dev/null || true
}
trap cleanup EXIT INT TERM HUP

if [ ! -d "$REQUEST_DIR" ]; then
  log "no pending update request"
  exit 0
fi

CURRENT_IMAGE="$(grep '^SHARE_IMAGE=' "$ENV_FILE" 2>/dev/null | head -n1 | cut -d= -f2- || true)"
FROM_VERSION="$CURRENT_IMAGE"
case "$CURRENT_IMAGE" in
  "$IMAGE_REPO:"*) FROM_VERSION="${CURRENT_IMAGE#"$IMAGE_REPO:"}" ;;
esac

REQUEST_ID=""
TARGET_VERSION=""
if [ -f "$REQUEST_DIR/request.json" ]; then
  REQUEST_TEXT="$(tr '\n' ' ' < "$REQUEST_DIR/request.json")"
  REQUEST_ID="$(printf '%s\n' "$REQUEST_TEXT" | sed -n 's/.*"requestId"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1)"
  TARGET_VERSION="$(printf '%s\n' "$REQUEST_TEXT" | sed -n 's/.*"targetVersion"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1)"
fi

json_escape() {
  printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'
}

write_status() {
  state="$1"
  message="$2"
  from_v="${3:-$FROM_VERSION}"
  to_v="${4:-$TARGET_VERSION}"
  now="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  tmp="$STATUS_FILE.tmp.$$"
  {
    printf '{\n'
    printf '  "state": "%s",\n' "$(json_escape "$state")"
    if [ -n "$REQUEST_ID" ]; then
      printf '  "requestId": "%s",\n' "$(json_escape "$REQUEST_ID")"
    fi
    if [ -n "$from_v" ]; then
      printf '  "fromVersion": "%s",\n' "$(json_escape "$from_v")"
    fi
    if [ -n "$to_v" ]; then
      printf '  "toVersion": "%s",\n' "$(json_escape "$to_v")"
    fi
    printf '  "message": "%s",\n' "$(json_escape "$message")"
    printf '  "updatedAt": "%s"\n}\n' "$now"
  } > "$tmp"
  chmod 644 "$tmp" 2>/dev/null || true
  mv "$tmp" "$STATUS_FILE"
}

set_env_image() {
  image="$1"
  tmp="$ENV_FILE.tmp.$$"
  umask 077
  if grep -q '^SHARE_IMAGE=' "$ENV_FILE"; then
    NEW_IMAGE="$image" awk '
      BEGIN { v = ENVIRON["NEW_IMAGE"] }
      index($0, "SHARE_IMAGE=") == 1 { print "SHARE_IMAGE=" v; next }
      { print }
    ' "$ENV_FILE" > "$tmp"
  else
    cat "$ENV_FILE" > "$tmp"
    printf 'SHARE_IMAGE=%s\n' "$image" >> "$tmp"
  fi
  chmod 600 "$tmp" 2>/dev/null || true
  mv "$tmp" "$ENV_FILE"
}

wait_healthy() {
  elapsed=0
  while [ "$elapsed" -lt "$HEALTH_TIMEOUT" ]; do
    status="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$CONTAINER_NAME" 2>/dev/null || true)"
    case "$status" in
      healthy)
        return 0
        ;;
      unhealthy|exited|dead)
        return 1
        ;;
    esac
    sleep 2
    elapsed=$((elapsed + 2))
  done
  return 1
}

rm -rf "$PROCESSING_DIR"
if ! mv "$REQUEST_DIR" "$PROCESSING_DIR"; then
  log "could not claim update request"
  exit 0
fi

if ! printf '%s\n' "$REQUEST_ID" | grep -Eq '^[0-9a-f]{16,64}$' ||
  ! printf '%s\n' "$TARGET_VERSION" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' ||
  [ "$CURRENT_IMAGE" = "" ]; then
  log "invalid update request (request=$REQUEST_ID target=$TARGET_VERSION)"
  write_status "failed" "无效的升级请求参数" "$FROM_VERSION" ""
  exit 0
fi

TARGET_IMAGE="${IMAGE_REPO}:${TARGET_VERSION}"
LOG_FILE="$CONTROL_DIR/update.log"
log "starting update request=$REQUEST_ID from=$FROM_VERSION to=$TARGET_VERSION"
write_status "pulling" "正在拉取镜像 ${TARGET_VERSION}" "$FROM_VERSION" "$TARGET_VERSION"

set_env_image "$TARGET_IMAGE"
cd "$INSTALL_DIR"

if ! docker compose pull >>"$LOG_FILE" 2>&1; then
  log "docker compose pull failed"
  set_env_image "$CURRENT_IMAGE"
  write_status "failed" "拉取镜像失败，当前容器保持旧版本" "$FROM_VERSION" "$TARGET_VERSION"
  exit 0
fi

write_status "recreating" "正在重建并重启容器" "$FROM_VERSION" "$TARGET_VERSION"
if ! docker compose up -d --force-recreate >>"$LOG_FILE" 2>&1; then
  log "docker compose up failed; rolling back"
  write_status "recreating" "新版本容器启动失败，正在回滚到 ${FROM_VERSION}" "$FROM_VERSION" "$TARGET_VERSION"
  set_env_image "$CURRENT_IMAGE"
  docker compose up -d --force-recreate >>"$LOG_FILE" 2>&1 || true
  if wait_healthy; then
    log "rollback succeeded"
    write_status "rolled_back" "新版本启动失败，已自动回滚到 ${FROM_VERSION}" "$FROM_VERSION" "$TARGET_VERSION"
  else
    log "rollback failed"
    write_status "rollback_failed" "新版本启动失败且自动回滚失败，请登录服务器检查" "$FROM_VERSION" "$TARGET_VERSION"
  fi
  exit 0
fi

if wait_healthy; then
  log "update succeeded"
  write_status "succeeded" "已升级到 ${TARGET_VERSION}" "$FROM_VERSION" "$TARGET_VERSION"
  exit 0
fi

log "new container failed health check; rolling back"
write_status "recreating" "新版本健康检查失败，正在回滚到 ${FROM_VERSION}" "$FROM_VERSION" "$TARGET_VERSION"
set_env_image "$CURRENT_IMAGE"
docker compose up -d --force-recreate >>"$LOG_FILE" 2>&1 || true
if wait_healthy; then
  log "rollback succeeded"
  write_status "rolled_back" "新版本健康检查失败，已自动回滚到 ${FROM_VERSION}" "$FROM_VERSION" "$TARGET_VERSION"
else
  log "rollback failed"
  write_status "rollback_failed" "新版本健康检查失败且自动回滚失败，请登录服务器检查" "$FROM_VERSION" "$TARGET_VERSION"
fi
exit 0
