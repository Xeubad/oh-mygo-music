#!/usr/bin/env bash
# 把 mygo 的 screencast 补丁应用到模块缓存的一份副本，并生成 go.work。
# 必须在 go build / go test / go tool mygo 之前运行；CI 和本地开发相同。
set -euo pipefail
cd "$(dirname "$0")/../.."

# 已有工作区时 go list 会显示 replace 后的本地版本，先移除再读 go.mod 的版本。
rm -f go.work go.work.sum

version=$(go list -m -f '{{.Version}}' github.com/egoist/mygo)
moddir="$(go env GOMODCACHE)/github.com/egoist/mygo@$version"
if [ ! -d "$moddir" ]; then
	go mod download "github.com/egoist/mygo@$version"
fi

dest=".cache/mygo-$version"
rm -rf "$dest"
mkdir -p .cache
cp -r "$moddir" "$dest"
chmod -R u+w "$dest"
# 归一化行尾(去 CR)：Windows 检出会把补丁转成 CRLF，而模块源码是 LF，否则 hunk 对不上。
# git apply 比 patch 更常见；它不需要目标目录是 Git 仓库。
patchfile="$(pwd)/tools/mygo-screencast/screencast.patch"
lfpatch="$(pwd)/$dest/screencast.lf.patch"
tr -d '\r' < "$patchfile" > "$lfpatch"
(cd "$dest" && git apply -p1 "$lfpatch")
rm -f "$lfpatch"

if ! grep -q '^func (w \*Window) StartScreencast(' "$dest/window.go" ||
   ! grep -q '^func (w \*Window) StopScreencast(' "$dest/window.go" ||
   ! grep -q '^func (w \*window) StartScreencast(' "$dest/internal/windows/webview.go" ||
   ! grep -q '^func (w \*window) StopScreencast(' "$dest/internal/windows/webview.go"; then
    echo "mygo $version: screencast patch did not add the expected methods" >&2
    exit 1
fi

cat > go.work <<EOF
go 1.27.3

use (
	.
	./$dest
)
EOF

echo "mygo $version patched at $dest"
