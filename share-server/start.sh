umask 077
if [ ! -e .env ]; then
  { printf 'SHARE_TOKEN='; openssl rand -hex 32; } > .env
fi
docker compose up -d --build
curl -fsS http://127.0.0.1:8080/healthz
