#!/bin/sh
set -eu

INSTALL_DIR="${INSTALL_DIR:-/opt/oh-mygo-share-server}"
CONTAINER_NAME="oh-mygo-share-server"
IMAGE_REPO="ghcr.io/xeubad/oh-mygo-music-share-server"
DEFAULT_SHARE_VERSION="v0.2.2"
UPDATE_SCRIPT_URL="${SHARE_UPDATE_SCRIPT_URL:-https://raw.githubusercontent.com/Xeubad/oh-mygo-music/main/share-server/scripts/update.sh}"
SHARE_TAGS_URL="https://api.github.com/repos/Xeubad/oh-mygo-music/git/matching-refs/tags/share-server-v"
PROJECT_NAME="$(printf '%s' "$(basename "$INSTALL_DIR")" | tr '[:upper:]' '[:lower:]' | tr -cd 'a-z0-9_-')"
SHARE_IMAGE="${SHARE_IMAGE-}"
SHARE_PUBLIC_ORIGIN="${SHARE_PUBLIC_ORIGIN-}"
SHARE_PORT="${SHARE_PORT-}"
SHARE_TTL="${SHARE_TTL-}"
SHARE_VERSION_ARG="${SHARE_VERSION_ARG:-${SHARE_VERSION-}}"

IMAGE_SET=0
VERSION_SET=0
ORIGIN_SET=0
PORT_SET=0
TTL_SET=0
if [ -n "$SHARE_IMAGE" ]; then IMAGE_SET=1; fi
if [ -n "$SHARE_VERSION_ARG" ]; then VERSION_SET=1; fi
if [ -n "$SHARE_PUBLIC_ORIGIN" ]; then ORIGIN_SET=1; fi
if [ -n "$SHARE_PORT" ]; then PORT_SET=1; fi
if [ -n "$SHARE_TTL" ]; then TTL_SET=1; fi

if [ -z "$SHARE_PORT" ]; then SHARE_PORT="8080"; fi
if [ -z "$SHARE_TTL" ]; then SHARE_TTL="168h"; fi

usage() {
  cat <<EOF
用法: sh install.sh [选项]

选项:
  --dir <路径>       部署目录（默认: /opt/oh-mygo-share-server）
  --image <镜像>     容器镜像（默认自动解析最新版本，如 ${IMAGE_REPO}:${DEFAULT_SHARE_VERSION}）
  --version <版本>   指定镜像版本标签，如 v0.2.2
  --origin <地址>    对外访问源地址，不带路径（默认本机回环；交互终端会提示输入公网 HTTPS 域名）
  --port <端口>      宿主机监听端口，仅绑定 127.0.0.1（默认: 8080；被占用时自动选择空闲端口）
  --ttl <时长>       分享有效期（默认: 168h）
  -h, --help         显示帮助

环境变量同样支持: INSTALL_DIR, SHARE_IMAGE, SHARE_VERSION, SHARE_PUBLIC_ORIGIN, SHARE_PORT, SHARE_TTL, SHARE_TOKEN, SHARE_ALLOWED_ORIGINS
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --dir)
      [ "$#" -ge 2 ] || { echo "错误: --dir 缺少参数值" >&2; exit 1; }
      INSTALL_DIR="$2"
      shift 2
      ;;
    --image)
      [ "$#" -ge 2 ] || { echo "错误: --image 缺少参数值" >&2; exit 1; }
      SHARE_IMAGE="$2"
      IMAGE_SET=1
      shift 2
      ;;
    --version)
      [ "$#" -ge 2 ] || { echo "错误: --version 缺少参数值" >&2; exit 1; }
      SHARE_VERSION_ARG="$2"
      VERSION_SET=1
      shift 2
      ;;
    --origin)
      [ "$#" -ge 2 ] || { echo "错误: --origin 缺少参数值" >&2; exit 1; }
      SHARE_PUBLIC_ORIGIN="$2"
      ORIGIN_SET=1
      shift 2
      ;;
    --port)
      [ "$#" -ge 2 ] || { echo "错误: --port 缺少参数值" >&2; exit 1; }
      SHARE_PORT="$2"
      PORT_SET=1
      shift 2
      ;;
    --ttl)
      [ "$#" -ge 2 ] || { echo "错误: --ttl 缺少参数值" >&2; exit 1; }
      SHARE_TTL="$2"
      TTL_SET=1
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "未知参数: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

if ! command -v docker >/dev/null 2>&1; then
  echo "错误: 未检测到 docker，请先安装 Docker。" >&2
  exit 1
fi

if ! docker compose version >/dev/null 2>&1; then
  echo "错误: 未检测到 docker compose (v2)，请先安装 Docker Compose 插件。" >&2
  exit 1
fi

if ! mkdir -p "$INSTALL_DIR" 2>/dev/null; then
  echo "错误: 无法创建目录 $INSTALL_DIR，请使用 sudo 运行或通过 --dir 指定可写目录。" >&2
  exit 1
fi

if [ ! -w "$INSTALL_DIR" ]; then
  echo "错误: 目录 $INSTALL_DIR 不可写，请使用 sudo 运行或检查目录权限。" >&2
  exit 1
fi

cd "$INSTALL_DIR"

resolve_latest_version() {
  if command -v curl >/dev/null 2>&1; then
    body="$(curl -fsSL --max-time 6 "${SHARE_TAGS_URL}?per_page=100" 2>/dev/null || true)"
    if [ -n "$body" ]; then
      latest="$(printf '%s' "$body" | grep -oE 'refs/tags/share-server-v[0-9]+\.[0-9]+\.[0-9]+' | sed 's|.*share-server-||' | sort -V 2>/dev/null | tail -n1 || true)"
      if [ -z "$latest" ]; then
        latest="$(printf '%s' "$body" | grep -oE 'refs/tags/share-server-v[0-9]+\.[0-9]+\.[0-9]+' | sed 's|.*share-server-||' | head -n1 || true)"
      fi
      if [ -n "$latest" ]; then
        printf '%s' "$latest"
        return 0
      fi
    fi
  fi
  return 1
}

prompt_origin_interactive() {
  default_port="$1"
  case "$SHARE_PUBLIC_ORIGIN" in
    https://*|http://127.0.0.1:*|http://localhost:*) return 0 ;;
  esac
  if ! ( : < /dev/tty > /dev/tty ) 2>/dev/null; then
    return 1
  fi
  printf '请输入公网 HTTPS 域名（如 https://music.example.com，直接回车使用本机地址 http://127.0.0.1:%s）: ' "$default_port" > /dev/tty
  if ! IFS= read -r answer < /dev/tty; then
    return 1
  fi
  answer="$(printf '%s' "$answer" | tr -d ' \t\r\n')"
  if [ -z "$answer" ]; then
    return 1
  fi
  case "$answer" in
    https://*|http://127.0.0.1:*|http://localhost:*)
      SHARE_PUBLIC_ORIGIN="${answer%/}"
      ORIGIN_SET=1
      return 0
      ;;
    *)
      echo "提示: 输入地址需以 https:// 开头（或本机回环地址），已改用本机默认地址。" >&2
      return 1
      ;;
  esac
}

systemd_available() {
  command -v systemctl >/dev/null 2>&1 || return 1
  [ -d /run/systemd/system ] || return 1
  if [ -r /proc/1/comm ] && ! grep -q '^systemd$' /proc/1/comm 2>/dev/null; then
    return 1
  fi
  return 0
}

install_host_updater() {
  if ! systemd_available; then
    echo "提示: 未检测到 systemd，跳过宿主机自动更新器安装；/update 页面将提示自动更新未启用。" >&2
    rm -f "$INSTALL_DIR/control/updater-ready"
    return 0
  fi
  if [ ! -w /etc/systemd/system ] && [ "$(id -u)" -ne 0 ]; then
    echo "提示: 当前不是 root，无法安装宿主机 systemd 更新器；请使用 sudo 重新运行。" >&2
    rm -f "$INSTALL_DIR/control/updater-ready"
    return 0
  fi
  dest="$INSTALL_DIR/update.sh"
  tmp="$dest.tmp.$$"
  fetched=0
  if [ -f "$0" ] && [ -f "$(dirname "$0")/update.sh" ]; then
    if cp "$(dirname "$0")/update.sh" "$tmp" 2>/dev/null; then fetched=1; fi
  fi
  if [ "$fetched" -eq 0 ] && command -v curl >/dev/null 2>&1; then
    if curl -fsSL --max-time 15 "$UPDATE_SCRIPT_URL" -o "$tmp" 2>/dev/null; then fetched=1; fi
  fi
  if [ "$fetched" -ne 1 ]; then
    rm -f "$tmp"
    echo "警告: 下载宿主机更新脚本失败，跳过自动更新器安装；稍后重新运行安装脚本即可。" >&2
    rm -f "$INSTALL_DIR/control/updater-ready"
    return 0
  fi
  chmod 755 "$tmp"
  mv "$tmp" "$dest"
  unit_dir="/etc/systemd/system"
  mkdir -p "$unit_dir" 2>/dev/null || return 0
  cat > "$unit_dir/oh-mygo-share-server-update.service" <<EOF
[Unit]
Description=Update Oh MyGo Share server container
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=oneshot
Environment=INSTALL_DIR=$INSTALL_DIR
Environment=PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
ExecStart=$INSTALL_DIR/update.sh
EOF
  cat > "$unit_dir/oh-mygo-share-server-update.path" <<EOF
[Unit]
Description=Watch Oh MyGo Share update requests

[Path]
PathExists=$INSTALL_DIR/control/request
Unit=oh-mygo-share-server-update.service

[Install]
WantedBy=multi-user.target
EOF
  if systemctl daemon-reload && systemctl enable oh-mygo-share-server-update.path >/dev/null 2>&1 && systemctl restart oh-mygo-share-server-update.path; then
    touch "$INSTALL_DIR/control/updater-ready"
    chmod 644 "$INSTALL_DIR/control/updater-ready" 2>/dev/null || true
    echo "已安装并启用宿主机自动更新器（systemd path）。"
  else
    rm -f "$INSTALL_DIR/control/updater-ready"
    echo "警告: 安装 systemd 自动更新器失败，请检查 systemd 状态；容器仍可正常使用。" >&2
  fi
}

mkdir -p "$INSTALL_DIR/control"
chown 10001:10001 "$INSTALL_DIR/control" 2>/dev/null || true
chmod 700 "$INSTALL_DIR/control" 2>/dev/null || true

generate_token() {
  if [ -n "${SHARE_TOKEN:-}" ]; then
    printf '%s' "$SHARE_TOKEN"
    return
  fi
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 32
    return
  fi
  if [ -r /dev/urandom ] && command -v od >/dev/null 2>&1; then
    od -An -N32 -tx1 /dev/urandom | tr -d ' \n'
    return
  fi
  echo "错误: 无法自动生成 SHARE_TOKEN（缺少 openssl 和 /dev/urandom），请通过 SHARE_TOKEN 环境变量传入。" >&2
  exit 1
}

env_get() {
  key="$1"
  if [ -f .env ]; then
    grep "^${key}=" .env 2>/dev/null | head -n1 | cut -d= -f2- || true
  fi
}

env_set() {
  key="$1"
  val="$2"
  tmp=".env.tmp.$$"
  umask 077
  if grep -q "^${key}=" .env 2>/dev/null; then
    KEY="$key" VAL="$val" awk '
      BEGIN { k = ENVIRON["KEY"]; v = ENVIRON["VAL"] }
      index($0, k "=") == 1 { print k "=" v; next }
      { print }
    ' .env > "$tmp"
  else
    cat .env > "$tmp"
    printf '%s=%s\n' "$key" "$val" >> "$tmp"
  fi
  mv "$tmp" .env
  chmod 600 .env 2>/dev/null || true
}

validate_port() {
  case "$1" in
    ''|*[!0-9]*)
      echo "错误: 端口必须是数字: $1" >&2
      exit 1
      ;;
  esac
  if [ "$1" -lt 1 ] || [ "$1" -gt 65535 ]; then
    echo "错误: 端口超出范围 (1-65535): $1" >&2
    exit 1
  fi
}

port_in_use() {
  port="$1"
  linux_checked=0
  if [ -r /proc/net/tcp ] || [ -r /proc/net/tcp6 ]; then
    linux_checked=1
    hex="$(printf '%04X' "$port" 2>/dev/null || true)"
    if [ -n "$hex" ]; then
      if [ -r /proc/net/tcp ] && awk -v h="$hex" 'NR>1 && toupper($4)=="0A" && substr($2, length($2)-3)==h {found=1} END{exit found?0:1}' /proc/net/tcp; then
        return 0
      fi
      if [ -r /proc/net/tcp6 ] && awk -v h="$hex" 'NR>1 && toupper($4)=="0A" && substr($2, length($2)-3)==h {found=1} END{exit found?0:1}' /proc/net/tcp6; then
        return 0
      fi
    fi
  fi
  if command -v docker >/dev/null 2>&1; then
    if docker ps --filter "publish=${port}" --format '{{.ID}}' 2>/dev/null | grep -q .; then
      return 0
    fi
  fi
  if [ "$linux_checked" -eq 0 ]; then
    if command -v lsof >/dev/null 2>&1 && lsof -nP -iTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1; then
      return 0
    fi
    if command -v ss >/dev/null 2>&1 && ss -ltnH 2>/dev/null | awk -v p=":${port}" 'substr($4, length($4)-length(p)+1)==p {found=1} END{exit found?0:1}'; then
      return 0
    fi
    if command -v python3 >/dev/null 2>&1; then
      if python3 - "$port" <<'PY' >/dev/null 2>&1
import socket, sys
p = int(sys.argv[1])
for family, addr in ((socket.AF_INET, '127.0.0.1'), (socket.AF_INET6, '::')):
    try:
        s = socket.socket(family, socket.SOCK_STREAM)
    except OSError:
        continue
    try:
        s.bind((addr, p))
    except OSError:
        sys.exit(0)
    finally:
        s.close()
sys.exit(1)
PY
      then
        return 0
      fi
    fi
  fi
  return 1
}

is_own_container_port() {
  port="$1"
  [ -n "$PROJECT_NAME" ] || return 1
  docker ps --filter "publish=${port}" --format '{{.Label "com.docker.compose.project"}}' 2>/dev/null | grep -Fx "$PROJECT_NAME" >/dev/null 2>&1
}

find_free_port() {
  start="$1"
  cand=$((start + 1))
  tries=1
  while [ "$tries" -le 200 ]; do
    if [ "$cand" -gt 65535 ]; then
      cand=8080
      if [ "$cand" -eq "$start" ]; then
        cand=1024
      fi
    fi
    if [ "$cand" -ne "$start" ] && ! port_in_use "$cand"; then
      printf '%s' "$cand"
      return 0
    fi
    cand=$((cand + 1))
    tries=$((tries + 1))
  done
  return 1
}

update_loopback_origin() {
  old_port="$1"
  new_port="$2"
  cur="$(env_get SHARE_PUBLIC_ORIGIN)"
  case "$cur" in
    "http://127.0.0.1:${old_port}"|"http://127.0.0.1:${old_port}/")
      env_set SHARE_PUBLIC_ORIGIN "http://127.0.0.1:${new_port}"
      ;;
    "http://localhost:${old_port}"|"http://localhost:${old_port}/")
      env_set SHARE_PUBLIC_ORIGIN "http://localhost:${new_port}"
      ;;
  esac
}

if [ ! -e .env ]; then
  if [ "$VERSION_SET" -eq 1 ]; then
    if ! printf '%s\n' "$SHARE_VERSION_ARG" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
      echo "错误: --version 格式应为 vX.Y.Z: $SHARE_VERSION_ARG" >&2
      exit 1
    fi
    SHARE_IMAGE="${IMAGE_REPO}:${SHARE_VERSION_ARG}"
    IMAGE_SET=1
  fi
  if [ -z "$SHARE_IMAGE" ]; then
    if LATEST_VERSION="$(resolve_latest_version)"; then
      SHARE_IMAGE="${IMAGE_REPO}:${LATEST_VERSION}"
    else
      SHARE_IMAGE="${IMAGE_REPO}:${DEFAULT_SHARE_VERSION}"
    fi
  fi
  if [ -z "$SHARE_PUBLIC_ORIGIN" ]; then
    if ! prompt_origin_interactive "$SHARE_PORT"; then
      SHARE_PUBLIC_ORIGIN="http://127.0.0.1:${SHARE_PORT}"
    fi
  fi
  umask 077
  TOKEN="$(generate_token)"
  cat > .env <<EOF
SHARE_IMAGE=${SHARE_IMAGE}
SHARE_TOKEN=${TOKEN}
SHARE_PUBLIC_ORIGIN=${SHARE_PUBLIC_ORIGIN}
SHARE_PORT=${SHARE_PORT}
SHARE_TTL=${SHARE_TTL}
EOF
  chmod 600 .env 2>/dev/null || true
  echo "已生成配置文件: $INSTALL_DIR/.env"
else
  echo "检测到已有配置文件 $INSTALL_DIR/.env，保留现有令牌与配置。"
  if [ "$VERSION_SET" -eq 1 ]; then
    if ! printf '%s\n' "$SHARE_VERSION_ARG" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
      echo "错误: --version 格式应为 vX.Y.Z: $SHARE_VERSION_ARG" >&2
      exit 1
    fi
    SHARE_IMAGE="${IMAGE_REPO}:${SHARE_VERSION_ARG}"
    IMAGE_SET=1
  fi
  if [ "$IMAGE_SET" -eq 1 ]; then env_set SHARE_IMAGE "$SHARE_IMAGE"; fi
  if [ "$ORIGIN_SET" -eq 1 ]; then env_set SHARE_PUBLIC_ORIGIN "$SHARE_PUBLIC_ORIGIN"; fi
  if [ "$PORT_SET" -eq 1 ]; then env_set SHARE_PORT "$SHARE_PORT"; fi
  if [ "$TTL_SET" -eq 1 ]; then env_set SHARE_TTL "$SHARE_TTL"; fi
  if [ -z "$(env_get SHARE_IMAGE)" ]; then
    if [ -z "$SHARE_IMAGE" ]; then
      if LATEST_VERSION="$(resolve_latest_version)"; then
        SHARE_IMAGE="${IMAGE_REPO}:${LATEST_VERSION}"
      else
        SHARE_IMAGE="${IMAGE_REPO}:${DEFAULT_SHARE_VERSION}"
      fi
    fi
    env_set SHARE_IMAGE "$SHARE_IMAGE"
  fi
  if [ -z "$(env_get SHARE_TOKEN)" ]; then env_set SHARE_TOKEN "$(generate_token)"; fi
  if [ -z "$(env_get SHARE_PUBLIC_ORIGIN)" ]; then
    port_for_origin="$(env_get SHARE_PORT)"
    port_for_origin="${port_for_origin:-$SHARE_PORT}"
    if [ -z "$SHARE_PUBLIC_ORIGIN" ]; then
      if ! prompt_origin_interactive "$port_for_origin"; then
        SHARE_PUBLIC_ORIGIN="http://127.0.0.1:${port_for_origin}"
      fi
    fi
    env_set SHARE_PUBLIC_ORIGIN "$SHARE_PUBLIC_ORIGIN"
  fi
  if [ -z "$(env_get SHARE_PORT)" ]; then env_set SHARE_PORT "$SHARE_PORT"; fi
  if [ -z "$(env_get SHARE_TTL)" ]; then env_set SHARE_TTL "$SHARE_TTL"; fi
fi

CUR_PORT="$(env_get SHARE_PORT)"
CUR_PORT="${CUR_PORT:-8080}"
CUR_PORT="$(printf '%s' "$CUR_PORT" | awk '{ sub(/^0+/, ""); print }')"
CUR_PORT="${CUR_PORT:-0}"
validate_port "$CUR_PORT"

CUR_ORIGIN="$(env_get SHARE_PUBLIC_ORIGIN)"
CUR_ORIGIN="${CUR_ORIGIN:-http://127.0.0.1:${CUR_PORT}}"

case "$CUR_ORIGIN" in
  http://127.0.0.1:*|http://localhost:*)
    echo "提示: 当前 SHARE_PUBLIC_ORIGIN=${CUR_ORIGIN} 为本机地址；如通过公网 HTTPS 域名反代访问，请使用 --origin https://你的域名 更新配置。" >&2
    ;;
esac

if port_in_use "$CUR_PORT"; then
  if is_own_container_port "$CUR_PORT"; then
    echo "端口 ${CUR_PORT} 正由当前分享服务器容器占用，将在更新时复用该端口。"
  else
    if NEW_PORT="$(find_free_port "$CUR_PORT")"; then
      echo "提示: 端口 ${CUR_PORT} 已被其他服务占用，自动切换为空闲端口 ${NEW_PORT}。" >&2
      env_set SHARE_PORT "$NEW_PORT"
      update_loopback_origin "$CUR_PORT" "$NEW_PORT"
      CUR_PORT="$NEW_PORT"
      CUR_ORIGIN="$(env_get SHARE_PUBLIC_ORIGIN)"
      CUR_ORIGIN="${CUR_ORIGIN:-http://127.0.0.1:${CUR_PORT}}"
    else
      echo "错误: 端口 ${CUR_PORT} 已被占用，且未找到可用空闲端口；请使用 --port 指定空闲端口。" >&2
      exit 1
    fi
  fi
fi

cat > compose.yaml <<'EOF'
services:
  share-server:
    container_name: oh-mygo-share-server
    image: ${SHARE_IMAGE:?请设置 SHARE_IMAGE 为已发布的镜像版本或摘要}
    environment:
      SHARE_LISTEN: 0.0.0.0:8080
      SHARE_PUBLIC_ORIGIN: ${SHARE_PUBLIC_ORIGIN:-http://127.0.0.1:8080}
      SHARE_ALLOWED_ORIGINS: ${SHARE_ALLOWED_ORIGINS:-}
      SHARE_TOKEN: ${SHARE_TOKEN:?请先配置 SHARE_TOKEN}
      SHARE_DATA_DIR: /var/lib/share-server
      SHARE_TTL: ${SHARE_TTL:-168h}
      SHARE_UPDATE_DIR: /control
    ports:
      - '127.0.0.1:${SHARE_PORT:-8080}:8080'
    volumes:
      - share-data:/var/lib/share-server
      - ./control:/control
    restart: unless-stopped
    security_opt:
      - no-new-privileges:true
    cap_drop:
      - ALL
    healthcheck:
      test: ['CMD', 'wget', '-q', '-O', '/dev/null', 'http://127.0.0.1:8080/healthz']
      interval: 15s
      timeout: 3s
      retries: 3
      start_period: 5s

volumes:
  share-data:
EOF

echo "已写入 Compose 文件: $INSTALL_DIR/compose.yaml"
echo "正在拉取镜像并启动服务..."

docker compose pull

OLD_CONTAINER="${PROJECT_NAME}-share-server-1"
if [ -n "$PROJECT_NAME" ] && [ "$OLD_CONTAINER" != "$CONTAINER_NAME" ]; then
  if docker ps -a --format '{{.Names}}' 2>/dev/null | grep -Fx "$OLD_CONTAINER" >/dev/null 2>&1; then
    echo "检测到旧容器名 ${OLD_CONTAINER}，正在移除并迁移为 ${CONTAINER_NAME}..."
    docker rm -f "$OLD_CONTAINER" >/dev/null 2>&1 || true
  fi
fi

if ! docker compose up -d; then
  echo "错误: 容器启动失败。请检查端口占用情况或查看日志：" >&2
  echo "  cd $INSTALL_DIR && docker compose ps" >&2
  echo "  cd $INSTALL_DIR && docker compose logs share-server" >&2
  echo "  ss -ltnp | grep :${CUR_PORT} 或 docker ps --filter publish=${CUR_PORT}" >&2
  exit 1
fi

health_check() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsS "http://127.0.0.1:${CUR_PORT}/healthz" >/dev/null 2>&1
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O /dev/null "http://127.0.0.1:${CUR_PORT}/healthz" >/dev/null 2>&1
  else
    return 1
  fi
}

if command -v curl >/dev/null 2>&1 || command -v wget >/dev/null 2>&1; then
  echo "正在等待健康检查..."
  i=0
  while [ "$i" -lt 15 ]; do
    if health_check; then
      echo "健康检查通过: http://127.0.0.1:${CUR_PORT}/healthz"
      break
    fi
    i=$((i + 1))
    sleep 1
  done
  if [ "$i" -ge 15 ]; then
    echo "警告: 健康检查在 15s 内未返回成功，请执行 docker compose -f $INSTALL_DIR/compose.yaml logs 查看日志。" >&2
  fi
fi

install_host_updater
UPDATER_STATUS="未启用"
if [ -f "$INSTALL_DIR/control/updater-ready" ]; then
  UPDATER_STATUS="已启用（systemd）"
fi

echo ""
echo "部署完成！"
echo "  部署目录: $INSTALL_DIR"
echo "  容器名称: $CONTAINER_NAME"
echo "  配置文件: $INSTALL_DIR/.env（隐藏文件，查看请用 ls -la）"
echo "  本机监听: http://127.0.0.1:${CUR_PORT}"
echo "  服务地址: $CUR_ORIGIN"
echo "  更新页面: ${CUR_ORIGIN%/}/update"
echo "  自动更新: $UPDATER_STATUS"
echo "  管理令牌: $(env_get SHARE_TOKEN)"
echo ""
echo "常用命令:"
echo "  查看状态: cd $INSTALL_DIR && docker compose ps"
echo "  查看日志: cd $INSTALL_DIR && docker compose logs -f share-server"
echo "  更新服务: cd $INSTALL_DIR && docker compose pull && docker compose up -d"
