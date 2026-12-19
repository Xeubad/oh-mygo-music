#!/bin/sh
set -eu

INSTALL_DIR="${INSTALL_DIR:-/opt/oh-mygo-share-server}"
SHARE_IMAGE="${SHARE_IMAGE:-ghcr.io/xeubad/oh-mygo-music-share-server:v0.2.0}"
SHARE_PUBLIC_ORIGIN="${SHARE_PUBLIC_ORIGIN:-http://127.0.0.1:8080}"
SHARE_PORT="${SHARE_PORT:-8080}"
SHARE_TTL="${SHARE_TTL:-168h}"

usage() {
  cat <<EOF
用法: sh install.sh [选项]

选项:
  --dir <路径>       部署目录（默认: /opt/oh-mygo-share-server）
  --image <镜像>     容器镜像（默认: ghcr.io/xeubad/oh-mygo-music-share-server:v0.2.0）
  --origin <地址>    对外访问源地址，不带路径（默认: http://127.0.0.1:8080）
  --port <端口>      宿主机监听端口，仅绑定 127.0.0.1（默认: 8080）
  --ttl <时长>       分享有效期（默认: 168h）
  -h, --help         显示帮助

环境变量同样支持: INSTALL_DIR, SHARE_IMAGE, SHARE_PUBLIC_ORIGIN, SHARE_PORT, SHARE_TTL, SHARE_TOKEN
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --dir)
      INSTALL_DIR="$2"
      shift 2
      ;;
    --image)
      SHARE_IMAGE="$2"
      shift 2
      ;;
    --origin)
      SHARE_PUBLIC_ORIGIN="$2"
      shift 2
      ;;
    --port)
      SHARE_PORT="$2"
      shift 2
      ;;
    --ttl)
      SHARE_TTL="$2"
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

cd "$INSTALL_DIR"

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

if [ ! -e .env ]; then
  umask 077
  TOKEN="$(generate_token)"
  cat > .env <<EOF
SHARE_IMAGE=${SHARE_IMAGE}
SHARE_TOKEN=${TOKEN}
SHARE_PUBLIC_ORIGIN=${SHARE_PUBLIC_ORIGIN}
SHARE_PORT=${SHARE_PORT}
SHARE_TTL=${SHARE_TTL}
EOF
  echo "已生成配置文件: $INSTALL_DIR/.env"
else
  echo "检测到已有配置文件 $INSTALL_DIR/.env，保留现有配置。"
fi

cat > compose.yaml <<'EOF'
services:
  share-server:
    image: ${SHARE_IMAGE:?请设置 SHARE_IMAGE 为已发布的镜像版本或摘要}
    environment:
      SHARE_LISTEN: 0.0.0.0:8080
      SHARE_PUBLIC_ORIGIN: ${SHARE_PUBLIC_ORIGIN:-http://127.0.0.1:8080}
      SHARE_TOKEN: ${SHARE_TOKEN:?请先配置 SHARE_TOKEN}
      SHARE_DATA_DIR: /var/lib/share-server
      SHARE_TTL: ${SHARE_TTL:-168h}
    ports:
      - '127.0.0.1:${SHARE_PORT:-8080}:8080'
    volumes:
      - share-data:/var/lib/share-server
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
docker compose up -d

PORT="$(grep '^SHARE_PORT=' .env | head -n1 | cut -d= -f2- || true)"
PORT="${PORT:-8080}"
ORIGIN="$(grep '^SHARE_PUBLIC_ORIGIN=' .env | head -n1 | cut -d= -f2- || true)"
ORIGIN="${ORIGIN:-http://127.0.0.1:${PORT}}"

if command -v curl >/dev/null 2>&1; then
  echo "正在等待健康检查..."
  i=0
  while [ "$i" -lt 15 ]; do
    if curl -fsS "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1; then
      echo "健康检查通过: http://127.0.0.1:${PORT}/healthz"
      break
    fi
    i=$((i + 1))
    sleep 1
  done
  if [ "$i" -ge 15 ]; then
    echo "警告: 健康检查在 15s 内未返回成功，请执行 docker compose -f $INSTALL_DIR/compose.yaml logs 查看日志。" >&2
  fi
fi

echo ""
echo "部署完成！"
echo "  部署目录: $INSTALL_DIR"
echo "  服务地址: $ORIGIN"
echo "  管理令牌: $(grep '^SHARE_TOKEN=' .env | head -n1 | cut -d= -f2-)"
echo ""
echo "常用命令:"
echo "  查看状态: docker compose -f $INSTALL_DIR/compose.yaml ps"
echo "  查看日志: docker compose -f $INSTALL_DIR/compose.yaml logs -f share-server"
echo "  更新服务: cd $INSTALL_DIR && docker compose pull && docker compose up -d"
