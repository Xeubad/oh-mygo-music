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
# Git for Windows may check out *.patch with CRLF; normalize a temporary copy
# because git apply matches hunk context byte-for-byte.
patchfile="$(pwd)/tools/mygo-screencast/screencast.patch"
normalized_patch=$(mktemp)
trap 'rm -f "$normalized_patch"' EXIT
perl -pe 's/\r\n/\n/g' "$patchfile" > "$normalized_patch"
(cd "$dest" && git apply -p1 "$normalized_patch")
# Fail fast if the intended API was not installed by the patch.
grep -Fq 'func (w *Window) StartScreencast' "$dest/window.go"
grep -Fq 'func (w *window) StartScreencast' "$dest/internal/windows/webview.go"

cat > go.work <<EOF
go 1.27.3

use (
	.
	./$dest
)
EOF

echo "mygo $version patched at $dest"
