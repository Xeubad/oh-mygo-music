package buildinfo

import (
	_ "embed"
	"encoding/json"
)

//go:embed release.json
var releaseJSON []byte

// Repository returns the owner/name this fork updates from, as release.json
// records it. It must match the GitHub repository that hosts the releases:
// a typo here only shows up as "no updates" for every listener.
func Repository() string {
	var release struct {
		Repository string `json:"repository"`
	}
	if err := json.Unmarshal(releaseJSON, &release); err != nil {
		panic(err)
	}
	return release.Repository
}

// PluginVersion returns the official version whose plugin APIs this fork supports.
func PluginVersion() string {
	var release struct {
		UpstreamVersion string `json:"upstreamVersion"`
	}
	if err := json.Unmarshal(releaseJSON, &release); err != nil {
		panic(err)
	}
	if release.UpstreamVersion == "" {
		panic("release.json is missing upstreamVersion")
	}
	// 翻页是 fork 的扩展，保留真实上游基线并用第四段区分旧宿主。
	if release.UpstreamVersion == "0.1.26" {
		return "0.1.26.1"
	}
	return release.UpstreamVersion
}

// Version returns this build's version from release.json. The framework
// reports none for an unpackaged build, and MCP clients reject a server
// info without one.
func Version() string {
	var release struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(releaseJSON, &release); err != nil {
		panic(err)
	}
	return release.Version
}
