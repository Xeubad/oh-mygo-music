"""Rebuild the offline stage with Python 3.12+, Node 22+ and npm (no Electron)."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
from urllib.request import Request, urlopen
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

HERE = Path(__file__).resolve().parent
COMMIT = "2ac1f6262d2f9f342217ea7a0b3df5bf63c9f72b"
ARCHIVE_SHA = "57ec8adaf68fa67cfcc85bf7fbd7be2c7836232ef39ed0649ef7c38eef4b8403"
PACKAGES = """
@applemusic-like-lyrics/ttml @chenglou/pretext @paper-design/shaders-react
@react-three/drei @react-three/fiber @react-three/postprocessing @tailwindcss/postcss
@vitejs/plugin-react @xmldom/xmldom animejs autoprefixer blueimp-md5 budoux buffer dexie
fflate framer-motion i18next lucide-react music-metadata opencc-js pinyin-pro pixi.js postcss react
react-colorful react-dom react-i18next react-window rolldown tailwindcss three twgl.js
vite wanakana zustand
""".split()


def fetch(url, dest):
    with urlopen(Request(url, headers={"User-Agent": "mygo-stage-build"}), timeout=90) as response:
        with dest.open("wb") as out:
            shutil.copyfileobj(response, out)


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def archive(tree, target):
    # 固定条目顺序和日期，避免每次构建的时间戳都改变嵌入资源。
    with ZipFile(target, "w") as out:
        for path in sorted(tree.rglob("*")):
            if path.is_file():
                info = ZipInfo(path.relative_to(tree).as_posix())
                info.compress_type = ZIP_DEFLATED
                out.writestr(info, path.read_bytes())


def stroke_assets(root, work):
    # 上游转换函数负责 APL 署名和坐标变换，下载器使用系统的公开网络代理。
    plugin = (root / "dev/nebbia/nebbiaStrokesPlugin.mjs").read_text(encoding="utf-8")
    commit = re.search(r"const ANIMCJK_COMMIT = '([a-f0-9]+)'", plugin)[1]
    sources = work / "strokes"
    sources.mkdir(exist_ok=True)
    for name, digest in re.findall(r"\{ file: '([^']+)', .*?sha256: '([a-f0-9]+)'", plugin):
        target = sources / Path(name).name
        if not target.exists() or hashlib.sha256(target.read_bytes()).hexdigest() != digest:
            fetch(f"https://raw.githubusercontent.com/parsimonhi/animCJK/{commit}/{name}", target)
        if hashlib.sha256(target.read_bytes()).hexdigest() != digest:
            raise ValueError(f"Unexpected stroke data: {name}")
    return str(sources)


def stage_fonts(dist, work):
    destination = dist / "fonts"
    destination.mkdir(exist_ok=True)
    remote = "https://unpkg.com/@fontsource/noto-serif-sc@5.2.9/"
    for name, digest in (
        ("files/noto-serif-sc-chinese-simplified-400-normal.woff2", "7dd5aea2df4644e916c2eb558bc8ed6ad6d8925c2c8e251fe68f7206da211696"),
        ("files/noto-serif-sc-chinese-simplified-500-normal.woff2", "9d33cebe088055160f26452f32e80c7dfce67c160310fdbd8a1b16e547e0811e"),
        ("LICENSE", "18aabf190848725e2576eefb5c29ba06aac1029d02132252a7f312eac2e50cf3"),
    ):
        cached = work / ("noto-" + Path(name).name)
        if not cached.exists():
            fetch(remote + name, cached)
        if hashlib.sha256(cached.read_bytes()).hexdigest() != digest:
            raise ValueError(f"Unexpected font asset: {name}")
        shutil.copyfile(cached, destination / Path(name).name)


def missing_notices(dist, work):
    # 这三个 npm 制品只标 SPDX，补入其源码库里的完整声明。
    for name, source, digest in (
        ("@pixi__colord", "omgovich/colord/13e3486ddb4093fa38ce88e6188060fef864863d/LICENSE.md", "7613d4594ee8b6163926af3435dae61c9e3d5a27cd137bd76a543ba40002d8fc"),
        ("@react-three__fiber", "pmndrs/react-three-fiber/" + "53ec672ac4a718971176" + "6b87ece18889abbb32d4" + "/LICENSE",
         "9c35b5de7b7493a707fffe4eb23bd2f7" + "f449153c1911f7c6eefb4e591fd5349a"),
        ("budoux", "google/budoux/v0.9.3/LICENSE", "58d1e17ffe5109a7ae296caafcadfdbe6a7d176f0bc4ab01e12a689b0499d8bd"),
    ):
        cache = work / (name + "-LICENSE")
        if not cache.exists():
            fetch("https://raw.githubusercontent.com/" + source, cache)
        if hashlib.sha256(cache.read_bytes()).hexdigest() != digest:
            raise ValueError("Changed license for " + name)
        shutil.copyfile(cache, dist / "licenses" / name / "LICENSE")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--work", type=Path, default=Path(tempfile.gettempdir()) / "mygo-stage-082")
    parser.add_argument("--reference", action="store_true", help="build the unmodified reference renderer in the external work directory")
    args = parser.parse_args()
    work = args.work.resolve()
    work.mkdir(parents=True, exist_ok=True)
    if work.is_relative_to(HERE.parents[1]):
        sys.exit("Use a build directory outside the checkout")
    packed = work / "folia.tar.gz"
    if not packed.exists():
        fetch(f"https://codeload.github.com/chthollyphile/folia-major/tar.gz/{COMMIT}", packed)
    if hashlib.sha256(packed.read_bytes()).hexdigest() != ARCHIVE_SHA:
        sys.exit("Unexpected Folia archive digest")
    root = work / f"folia-major-{COMMIT}"
    # 始终从已校验的归档还原上游文件；缓存依赖可复用。
    with tarfile.open(packed) as tar:
        tar.extractall(work, filter="data")
    lock = json.loads((root / "package-lock.json").read_text(encoding="utf-8"))
    deps = {name: lock["packages"]["node_modules/" + name]["version"] for name in PACKAGES}
    manifest = dict(name="oh-mygo-offline-stage", version="0.8.2", private=True, type="module", dependencies=deps)
    write_json(root / "package.json", manifest)
    lock["packages"][""] = {k: manifest[k] for k in ("name", "version", "dependencies")}
    lock["name"] = manifest["name"]
    write_json(root / "package-lock.json", lock)
    env = os.environ.copy()
    empty = work / "empty.npmrc"
    empty.touch()
    env.update(NPM_CONFIG_USERCONFIG=str(empty), NPM_CONFIG_GLOBALCONFIG=str(work / "global.npmrc"),
               NPM_CONFIG_REGISTRY="https://registry.npmjs.org", ELECTRON_SKIP_BINARY_DOWNLOAD="1",
               RAYON_NUM_THREADS="3", UV_THREADPOOL_SIZE="3", NODE_OPTIONS="--max-old-space-size=4096")
    npm = shutil.which("npm.cmd" if os.name == "nt" else "npm")
    subprocess.run([npm, "install", "--ignore-scripts", "--no-audit", "--no-fund", "--legacy-peer-deps"],
                   cwd=root, env=env, check=True)
    env["MYGO_STROKE_DATA"] = stroke_assets(root, work)
    env["MYGO_STAGE_REFERENCE"] = "1" if args.reference else "0"
    shutil.copytree(HERE / "frontend", root / "mygo", dirs_exist_ok=True)
    # Vite 的 CSS 扫描根目录是上游，字体由本地协议提供。
    subprocess.run(["node", "mygo/build.mjs"], cwd=root, env=env, check=True)
    dist = root / ("mygo-reference" if args.reference else "mygo-dist")
    if not (dist / "nebbia-strokes.json").is_file():
        sys.exit("Missing the licensed Nebbia stroke dataset")
    # 模组以静态文件随舞台发布，运行时由舞台按清单逐个载入；目录名就是模组 id。
    # 放在 index.html 旁边，模组里相对的 vendor、字体和内嵌页才解析得到。
    mods = dist / "mygo" / "mods"
    shutil.copytree(HERE / "frontend/modpack", mods, dirs_exist_ok=True)
    write_json(mods / "manifest.json", sorted(p.name for p in mods.iterdir() if (p / "client.mjs").is_file()))
    stage_fonts(dist, work)
    missing_notices(dist, work)
    shutil.copyfile(root / "LICENSE", dist / "FOLIA-LICENSE.txt")
    shutil.copyfile(root / "dev/icuFolia/jieba/LICENSE", dist / "JIEBA-LICENSE.txt")
    shutil.copyfile(root / "src/components/visualizer/nebbia/nebbiaRaindrop.LICENSE.txt", dist / "RAINDROP-LICENSE.txt")
    dest = work / ("reference.zip" if args.reference else "stage.zip")
    archive(dist, dest)
    if not args.reference:
        shutil.copyfile(dest, HERE / "stage.zip")
        share_stage = HERE.parents[1] / "share-server" / "internal" / "server" / "stage.zip"
        if share_stage.parent.is_dir():
            shutil.copyfile(dest, share_stage)
    print(f"{dest.stat().st_size:,} bytes, {COMMIT}")


if __name__ == "__main__":
    main()
