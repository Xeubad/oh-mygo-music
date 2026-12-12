package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"mygo-music/internal/plugin"
)

// found makes the check's find of gh at version what updating goes to, as it
// is right after a check.
func found(a *app, version string) {
	if a.installer.found == nil {
		a.installer.found = map[string]*plugin.Release{}
	}
	a.installer.found["gh"] = &plugin.Release{Repo: "o/gh", Version: version}
}

// A check that finds a new version installs it in the background while nothing
// plays, without the listener clicking Update.
func TestAutoUpdateAfterCheck(t *testing.T) {
	wasLatest, wasRelease := latestPlugin, fetchRelease
	defer func() { latestPlugin, fetchRelease = wasLatest, wasRelease }()
	latestPlugin = func(repo string) (*plugin.Release, error) {
		return &plugin.Release{Repo: repo, Version: "v0.2.0"}, nil
	}
	fetched := make(chan string, 1)
	fetchRelease = func(rel *plugin.Release, dir string) (*plugin.Pending, error) {
		fetched <- rel.Version
		return nil, errors.New("offline")
	}
	a := newTestApp()
	ch := posts(a)
	addFake(a, githubPlugin(t))
	a.checkPluginUpdates()
	until(t, ch, func() bool { return len(a.settings.PluginUpdates) == 1 })
	if got := wait(t, fetched, "the update download"); got != "v0.2.0" {
		t.Errorf("updated to %q", got)
	}
}

// The switch off leaves the update to the Update button.
func TestAutoUpdateSwitchOff(t *testing.T) {
	wasRelease := fetchRelease
	defer func() { fetchRelease = wasRelease }()
	fetched := make(chan string, 1)
	fetchRelease = func(rel *plugin.Release, dir string) (*plugin.Pending, error) {
		fetched <- rel.Version
		return nil, errors.New("offline")
	}
	a := newTestApp()
	posts(a)
	addFake(a, githubPlugin(t))
	a.settings.PluginUpdates = map[string]string{"gh": "v0.2.0"}
	a.settings.PluginAutoUpdateOff = true
	a.autoUpdatePlugins()
	select {
	case got := <-fetched:
		t.Fatalf("updated to %s with the switch off", got)
	case <-time.After(100 * time.Millisecond):
	}
}

// Updating the source a song plays from would restart it, so the update waits
// for playback to stop.
func TestAutoUpdateWaitsForPlayback(t *testing.T) {
	wasRelease := fetchRelease
	defer func() { fetchRelease = wasRelease }()
	fetched := make(chan string, 1)
	fetchRelease = func(rel *plugin.Release, dir string) (*plugin.Pending, error) {
		fetched <- rel.Version
		return nil, errors.New("offline")
	}
	a := newTestApp()
	posts(a)
	addFake(a, githubPlugin(t))
	found(a, "v0.2.0")
	a.settings.PluginUpdates = map[string]string{"gh": "v0.2.0"}
	a.pl.Hold(10 * time.Second)
	a.autoUpdatePlugins()
	if !a.installer.autoPending {
		t.Fatal("the update wasn't kept waiting")
	}
	select {
	case got := <-fetched:
		t.Fatalf("updated to %s while playing", got)
	case <-time.After(100 * time.Millisecond):
	}
}

// Once playback stops, the update that waited goes ahead.
func TestAutoUpdateRetriesWhenIdle(t *testing.T) {
	wasRelease := fetchRelease
	defer func() { fetchRelease = wasRelease }()
	fetched := make(chan string, 1)
	fetchRelease = func(rel *plugin.Release, dir string) (*plugin.Pending, error) {
		fetched <- rel.Version
		return nil, errors.New("offline")
	}
	a := newTestApp()
	ch := posts(a)
	addFake(a, githubPlugin(t))
	found(a, "v0.2.0")
	a.settings.PluginUpdates = map[string]string{"gh": "v0.2.0"}
	// 播放中检查留下的等待状态。
	a.installer.autoPending = true
	a.retryAutoUpdates()
	wait(t, fetched, "the update download")
	until(t, ch, func() bool { return !a.installer.autoPending })
}

// A version for a newer app is skipped: installing it would leave a plugin
// that can't load in place of the one that works.
func TestAutoUpdateSkipsNewerApp(t *testing.T) {
	wasRelease := fetchRelease
	defer func() { fetchRelease = wasRelease }()
	fetchRelease = func(rel *plugin.Release, dir string) (*plugin.Pending, error) {
		return &plugin.Pending{
			Release:  plugin.Release{Repo: rel.Repo, Version: rel.Version},
			Manifest: plugin.Manifest{ID: "gh", Name: "GH", MinAppVersion: "99.0"},
		}, nil
	}
	a := newTestApp()
	ch := posts(a)
	addFake(a, githubPlugin(t))
	found(a, "v0.2.0")
	a.settings.PluginUpdates = map[string]string{"gh": "v0.2.0"}
	a.autoUpdatePlugins()
	until(t, ch, func() bool { return a.installer.updateErr["gh"] != "" })
	if msg := a.installer.updateErr["gh"]; !strings.Contains(msg, "99.0") {
		t.Errorf("said %q", msg)
	}
	if a.installer.updating["gh"] {
		t.Error("still updating")
	}
}

// A version asking for new permissions never gets them on its own: the Update
// button asks first.
func TestAutoUpdateAsksBeforeNewPermissions(t *testing.T) {
	wasRelease := fetchRelease
	defer func() { fetchRelease = wasRelease }()
	fetched := make(chan struct{}, 1)
	fetchRelease = func(rel *plugin.Release, dir string) (*plugin.Pending, error) {
		fetched <- struct{}{}
		return &plugin.Pending{
			Release:  plugin.Release{Repo: rel.Repo, Version: rel.Version},
			Manifest: plugin.Manifest{ID: "gh", Name: "GH", Permissions: plugin.Permissions{Network: []string{"*"}}},
		}, nil
	}
	a := newTestApp()
	ch := posts(a)
	addFake(a, githubPlugin(t))
	found(a, "v0.2.0")
	a.settings.PluginUpdates = map[string]string{"gh": "v0.2.0"}
	a.autoUpdatePlugins()
	wait(t, fetched, "the download")
	until(t, ch, func() bool { return !a.installer.updating["gh"] })
	if ensureSignal(&a.installer.open).Peek() || a.installer.pending != nil {
		t.Error("asked about the new permissions without the listener starting it")
	}
	if a.settings.PluginUpdates["gh"] == "" {
		t.Error("the Update button went away")
	}
}
