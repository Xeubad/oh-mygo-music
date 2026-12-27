package buildinfo

import (
	_ "embed"
	"encoding/json"
)

//go:embed release.json
var releaseJSON []byte

var release struct {
	Repository      string `json:"repository"`
	UpstreamVersion string `json:"upstreamVersion"`
	Channel         string `json:"channel"`
}

func init() {
	if err := json.Unmarshal(releaseJSON, &release); err != nil {
		panic(err)
	}
}

// Repository is the owner/name of the GitHub repository that publishes updates.
func Repository() string { return release.Repository }

// Preview supplies the initial update preference, never overriding a listener's choice.
func Preview() bool { return release.Channel == "preview" }

// PluginVersion returns the official version whose plugin APIs this fork supports.
func PluginVersion() string {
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
