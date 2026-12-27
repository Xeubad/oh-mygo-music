import release from "./internal/buildinfo/release.json";

// The development app opens links of its own scheme, leaving installed links alone.
export default ({ command }: { command: string }) => ({
  name: "MyGo Music by XEU",
  // Keep the installed app's identity and credential namespace across upgrades.
  identifier: "dev.egoist.music",
  // slug 决定发行包与更新资源文件名前缀；保留应用 URL scheme 不变。
  slug: "mygo-music-xeu",
  version: release.version,
  out: "build",
  urlSchemes: [command === "dev" ? "mygo-music-dev" : "mygo-music"],
  // 更新日志随应用发布，设置里的「更新日志」离线也能看全部历史。
  resources: ["FORK_CHANGELOG.md"],
  updates: {
    publicKey: release.updatePublicKey,
    github: release.repository,
    changelog: "FORK_CHANGELOG.md",
    deltas: 3,
  },
  macos: {
    minimumSystemVersion: "13.0",
  },
  windows: {
    displayName: "MyGo Music by XEU",
    // Preserve existing installs and let the installer migrate the old EXE.
    installDirName: "MyGo Music",
    installerInclude: "scripts/installer.nsh",
  },
  linux: {
    comment: "A music player for your files and more",
    categories: ["AudioVideo", "Audio", "Player"],
    webview: false,
  },
});
