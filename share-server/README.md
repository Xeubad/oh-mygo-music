# XEU 分享服务器

给 MyGo Music by XEU 用的独立分享服务。桌面端上传有权分享的曲目后，接收方打开链接即可在同款律动舞台页面试听，不需要登录原音源。服务端使用独立 Go 模块，桌面端无需重新编译或更换接口。

官方预构建镜像（GitHub Container Registry，支持匿名拉取）：

```text
ghcr.io/xeubad/oh-mygo-music-share-server:v0.2.3
```

> 服务镜像标签（如 `v0.2.3`）独立于桌面端发行版本号；查看最新版本可前往 [GitHub Packages](https://github.com/Xeubad/oh-mygo-music/pkgs/container/oh-mygo-music-share-server)。

---

## 更新已发布的试听链接

请先升级分享服务，再用新版桌面端打开已有分享。修改歌词摘录、封面、模板或律动样式后，选择更新原链接即可保留网址、音频和到期时间。更换音质或裁剪范围时需要创建新链接，旧链接仍然有效。若其他设备已经更新了同一条分享，请重新打开后再编辑，以免覆盖对方的修改。

分享页默认使用发布时的律动设置。听众的调整只在当前浏览器中对这条链接生效，可以随时恢复。无歌词曲目支持跟随音频播放的声波律动。

## 一键脚本部署（curl 直接安装，默认 `/opt/oh-mygo-share-server`）

无需克隆整个仓库，直接拉取仓库中的安装脚本执行即可（也支持保存为文件后运行 `bash install.sh`）：

```sh
curl -fsSL https://raw.githubusercontent.com/Xeubad/oh-mygo-music/main/share-server/scripts/install.sh | sudo bash -s -- --origin https://你的域名
```

- **自动配置**：脚本会在 `/opt/oh-mygo-share-server` 创建目录、生成随机 `SHARE_TOKEN`（已有 `.env` 时保留现有令牌与配置）、自动查询最新 `share-server-vX.Y.Z` 镜像写入 `.env`（失败回退内置版本）、写入 `compose.yaml`、拉取镜像并启动健康检查。
- **未传 `--origin`**：交互终端中会提示输入公网 HTTPS 域名（直接回车使用本机回环默认）；非交互环境使用回环默认并打印提示。
- **端口冲突自动处理**：默认监听本机 `127.0.0.1:8080`。如果 8080 已被其他服务占用，脚本会自动探测并切换到下一个空闲端口（例如 `8081`），同时更新 `.env` 中的 `SHARE_PORT` 与回环 `SHARE_PUBLIC_ORIGIN`。也可手动指定端口：
  ```sh
  curl -fsSL https://raw.githubusercontent.com/Xeubad/oh-mygo-music/main/share-server/scripts/install.sh | sudo bash -s -- --origin https://你的域名 --port 18080
  ```
- **重复运行**：保留已有 `SHARE_TOKEN` 与 `share-data` 数据卷，并同步更新 `compose.yaml` 配置；可指定镜像版本：
  ```sh
  curl -fsSL https://raw.githubusercontent.com/Xeubad/oh-mygo-music/main/share-server/scripts/install.sh | sudo bash -s -- --version v0.2.3 --origin https://你的域名
  ```
- **Origin 校验自动兼容**：服务端除了 `SHARE_PUBLIC_ORIGIN` 外，会自动接受同主机反代请求（`X-Forwarded-Host` / `Host`）与回环配置下的请求来源；使用公网 HTTPS 反代时仍建议传 `--origin https://你的域名`，以保证分享链接与二维码使用公网域名。
- **固定容器名**：容器名为 `oh-mygo-share-server`（不再拼接成重复的 `oh-mygo-share-server-share-server-1`）；若从旧容器名升级，脚本会自动移除旧容器并保留 `share-data` 数据卷。
- **宿主机自动更新器**：检测到 systemd 时自动写入 `/opt/oh-mygo-share-server/update.sh` 与 `oh-mygo-share-server-update.{path,service}` 并启用；无 systemd 时跳过更新器，`/update` 页面会提示自动更新未启用。
- `.env` 是隐藏文件，查看端口与令牌：`sudo cat /opt/oh-mygo-share-server/.env`（或 `ls -la /opt/oh-mygo-share-server`）。

查看全部选项：`curl -fsSL https://raw.githubusercontent.com/Xeubad/oh-mygo-music/main/share-server/scripts/install.sh | bash -s -- --help`

---

## 快速部署手册（手动步骤）

前置要求：已安装 Docker 和 Docker Compose v2。

### 1. 创建部署目录

```sh
sudo mkdir -p /opt/oh-mygo-share-server
sudo chown "$USER:$USER" /opt/oh-mygo-share-server
cd /opt/oh-mygo-share-server
```

### 2. 创建配置文件 `.env`

生成随机管理令牌（`SHARE_TOKEN`）并写入基础环境变量。**仅首次部署时生成，不要覆盖已有 `.env`：**

```sh
umask 077
cat > .env <<EOF
SHARE_IMAGE=ghcr.io/xeubad/oh-mygo-music-share-server:v0.2.3
SHARE_TOKEN=$(openssl rand -hex 32)
SHARE_PUBLIC_ORIGIN=http://127.0.0.1:8080
SHARE_PORT=8080
SHARE_TTL=168h
EOF
```

参数说明：

| 变量 | 说明 | 默认值 |
| --- | --- | --- |
| `SHARE_IMAGE` | GHCR 镜像地址与版本标签（也可使用 `@sha256:…` 固定摘要） | 必填 |
| `SHARE_TOKEN` | 桌面端管理令牌，拥有全部分享管理权限，请勿泄露或提交 | 必填 |
| `SHARE_PUBLIC_ORIGIN` | 对外访问根地址（**不要附加末尾路径**）。公网部署请改为 `https://你的分享域名` | `http://127.0.0.1:8080` |
| `SHARE_PORT` | 宿主机监听端口（仅绑定 `127.0.0.1`）；一键脚本遇到端口占用会自动切换空闲端口 | `8080` |
| `SHARE_TTL` | 分享链接默认有效期（Go 时长格式，如 `168h` 为 7 天） | `168h` |
| `SHARE_ALLOWED_ORIGINS` | 额外允许的管理接口 Origin（逗号分隔，可选）；服务端已自动接受同主机反代来源，多域名场景可补充 | 空 |
| `SHARE_VERSION` | 镜像构建时注入的当前版本，用于 `/update` 页面展示 | 镜像标签版本 |
| `SHARE_UPDATE_DIR` | 容器内升级控制目录（compose 默认挂载 `/control`） | `/control` |

> 可选环境变量：`SHARE_RETENTION` 用于控制已失效/已停止分享的保留时长，后台清理任务每 2 分钟自动扫描一次并清理过期媒体与临时文件。

### 3. 创建 `compose.yaml`

在 `/opt/oh-mygo-share-server` 目录新建 `compose.yaml`（先创建升级控制目录并授权给容器内 `10001` 用户）：

```sh
mkdir -p /opt/oh-mygo-share-server/control
sudo chown 10001:10001 /opt/oh-mygo-share-server/control
```

```yaml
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
```

> 如果本机没有 `openssl`，也可把第 2 步的 `$(openssl rand -hex 32)` 换成任意 32 位以上随机字符串。

### 4. 拉取镜像并启动

```sh
docker compose pull
docker compose up -d
```

检查服务状态和健康检查接口：

```sh
docker compose ps
curl -fsS http://127.0.0.1:8080/healthz
```

返回正常即表示服务已就绪。

### 5. 查看管理令牌并接入桌面端

查看刚生成的 `SHARE_TOKEN`：

```sh
grep '^SHARE_TOKEN=' .env
```

打开桌面端「设置 → 分享」：
- **服务器地址**：本机测试填 `http://127.0.0.1:8080`（若一键脚本因端口占用自动切换，请以 `.env` 中的 `SHARE_PORT` 或脚本输出为准）；公网部署填你的 HTTPS 域名（如 `https://music.example.com`）。
- **管理令牌**：填入上面的 `SHARE_TOKEN` 值。

保存后，在歌曲「分享卡片」生成链接并打开验收。**回环地址 `127.0.0.1` 仅在本机可用，手机扫码无法连接。**

---

## 部署到公网（HTTPS 反向代理）

1. 将 `.env` 中的 `SHARE_PUBLIC_ORIGIN` 改为公网源地址（例如 `https://music.example.com`，不要带路径或尾斜杠），然后重建容器（`restart` 不会重载环境变量）：
   ```sh
   docker compose up -d --force-recreate
   ```
   > 服务端已自动兼容同主机反代请求与默认回环配置下的请求来源；但显式设置 `SHARE_PUBLIC_ORIGIN` 可确保分享链接、二维码与首页接入地址始终使用公网域名。多域名可在 `.env` 中追加 `SHARE_ALLOWED_ORIGINS=https://www.example.com,https://example.com`。
2. 将域名解析到服务器，在宿主机使用 Caddy / Nginx 等配置 HTTPS 反向代理，转发到 `127.0.0.1:8080`（若修改了 `SHARE_PORT`，请同步修改目标端口）：
   - 转发 `/api`、`/s`、首页 `/`、`/update` 及 `/_stage` 等同域静态资源。
   - 放行最大 `200 MiB` 的音频上传请求体，以及带 `Range` 头的试听请求。
   - 音频转码最长 5 分钟，反代读写超时需留足余量（建议 `360s`）。
   - 避免缓存分享页与媒体响应；日志中避免记录令牌或公开分享 ID。
3. 在桌面端填入公网 HTTPS 地址与 `SHARE_TOKEN`，使用另一台设备验证链接试听和二维码。

---

## 更新分享服务器（`/update` 页面与 API）

服务提供手动触发的自动升级能力（需要按上文通过一键脚本安装宿主机 systemd 更新器）：

1. 浏览器打开 `https://你的域名/update`，页面仅显示当前版本和令牌输入框。
2. 输入 `SHARE_TOKEN` 验证通过后显示最新版本与「开始升级」按钮（已是最新版本时禁用按钮）；令牌只保存在页面内存中，不写入 Cookie/localStorage/URL。
3. 点击升级后页面显示进度，容器重启期间会自动重试连接，恢复后显示成功 / 已自动回滚 / 失败。

命令行 API（使用桌面端同一管理令牌）：

```sh
TOKEN='你的 SHARE_TOKEN'
curl -fsS -H "Authorization: Bearer ${TOKEN}" https://你的域名/api/update/status
curl -fsS -X POST -H "Authorization: Bearer ${TOKEN}" https://你的域名/api/update
```

升级流程：

- share-server 将请求写入 `/control/request/request.json`，宿主机 systemd `PathExists` 触发 `/opt/oh-mygo-share-server/update.sh`。
- 更新器校验目标版本 `vX.Y.Z`，记录旧 `SHARE_IMAGE`，写回 `.env` 后执行 `docker compose pull` 与 `docker compose up -d --force-recreate`，等待容器健康检查（默认约 60 秒）。
- 拉取失败保留旧容器；新容器启动失败或健康检查超时则自动把 `.env` 回滚到旧版本并重建，结果写入 `/opt/oh-mygo-share-server/control/status.json`。
- 升级只更新 `.env` 中的 `SHARE_IMAGE` 并重建容器，不修改 `compose.yaml`；若新版本需要新的 compose 配置，重新执行一次 curl 安装脚本即可（保留令牌与数据卷）。
- 升级会短暂中断服务；正在进行的上传、转码、直链代下会中断并需重试，已有分享保存在 `share-data` 卷中不受影响。

常用运维命令：

```sh
systemctl status oh-mygo-share-server-update.path
journalctl -u oh-mygo-share-server-update.service -n 100 --no-pager
# 临时禁用自动更新器
systemctl disable --now oh-mygo-share-server-update.path
```

---

## 升级、运维与备份

### 升级版本

保持目录名（Compose 项目名）和 `share-data` 数据卷不变，备份数据后修改 `.env` 中的 `SHARE_IMAGE` 为新版本标签（如 `vX.Y.Z`），然后执行：

```sh
cd /opt/oh-mygo-share-server
docker compose pull
docker compose up -d
```

### 常用命令

```sh
# 查看日志
docker compose logs -f share-server
# 或直接按容器名查看
docker logs -f oh-mygo-share-server

# 重启服务
docker compose restart

# 停止并移除容器（保留 share-data 数据卷）
docker compose down
```

> **警告**：`docker compose down -v` 会永久删除 `share-data` 数据卷中的所有分享记录与音频文件，请勿在需要保留数据时执行。

### 备份提示

- `.env` 含管理令牌，请妥善保管，不要提交到仓库或公开分享。
- 分享链接为**持链接可访问**，并非私人账号授权；撤销或停止分享无法收回对方已保存的文件。
- 建议对 `share-data` 卷设置磁盘配额并纳入定期备份，勿将数据目录直接交给静态文件服务器。

---

## 从源码构建或本地运行

如果你在本仓库的 `share-server/` 目录开发或希望自行构建镜像：

### Docker Compose 本地构建

```sh
cd share-server
umask 077
if [ ! -e .env ]; then
  { printf 'SHARE_TOKEN='; openssl rand -hex 32; } > .env
fi
docker compose up -d --build
curl -fsS http://127.0.0.1:8080/healthz
```

仓库同时提供 `compose.yaml` 与 `compose.deploy.yaml` 叠加文件，可直接用于切换为 GHCR 镜像：

```sh
docker compose -f compose.yaml -f compose.deploy.yaml pull
docker compose -f compose.yaml -f compose.deploy.yaml up -d --no-build
```

### 直接用 Go 运行

需要 Go 与 `ffmpeg`（`PATH` 可发现）：

```sh
cd share-server
set -a; . ./.env; set +a
go run ./cmd/share-server
```

默认监听 `127.0.0.1:8080`，持久化目录为 `./data`，分享有效期 `168h`。可用 `SHARE_LISTEN`、`SHARE_DATA_DIR`、`SHARE_TTL` 覆盖，或用 `SHARE_TOKEN_FILE` 指向受限权限的凭据文件（此时不设置 `SHARE_TOKEN`）。

---

## 发布服务镜像

推送指向待发布提交的 `share-server-vX.Y.Z` 标签，`Share Server Image` 工作流会先跑服务端测试、网页播放器测试和桌面协议验收，再发布 `linux/amd64`（x86-64）镜像至 `ghcr.io/xeubad/oh-mygo-music-share-server:vX.Y.Z` 与 `:latest`，并把版本号通过 `SHARE_VERSION` 构建参数注入镜像。已发布的 `v0.1.0` 镜像包含 `amd64` 和 `arm64`。PR 和手动运行只做验证。

当前 GHCR 软件包支持匿名拉取；若以后改为私有包，部署机需先执行 `docker login ghcr.io`。

---

## 开发与验证

在 `share-server/` 目录运行 Go 测试和网页播放器测试（需要 Node.js 22 或更新版本）。

```sh
GOWORK=off go test ./...
node --test internal/server/share.test.mjs
```

在 `share-server/` 目录执行 `sh scripts/check-desktop.sh` 可复跑桌面协议验收（依赖 Docker Compose、Go、Python 3、OpenSSL 和 curl）。脚本使用独立容器、临时令牌和生成的测试音频，不读取已有 `.env` 或操作用户数据卷，退出时清理测试资源。该用例覆盖整曲、片段、分享复用和逐字歌词时间。

也可从仓库根目录运行 `go test ./internal/app -run '^TestShareClientProductionContract$' -count=1`，显式设置 `MM_SHARE_ACCEPTANCE_URL`、`MM_SHARE_ACCEPTANCE_TOKEN`、`MM_SHARE_ACCEPTANCE_AUDIO` 指向独立验收服务和测试音频。

服务架构与数据流见 [ARCHITECTURE.md](ARCHITECTURE.md)。
