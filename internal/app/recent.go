package app

import "mygo-music/internal/music"

const recentLimit = 100

// 两个音源的同号歌曲可能是不同录音，当前会话新听的歌排在磁盘记录之前。
func mergeRecent(groups ...[]music.Track) []music.Track {
	seen := make(map[trackKey]bool)
	var recent []music.Track
	for _, tracks := range groups {
		for _, tr := range tracks {
			key := trackKey{tr.Source, tr.ID}
			if tr.ID == "" || seen[key] || tr.Unavailable {
				continue
			}
			seen[key] = true
			recent = append(recent, tr)
			if len(recent) == recentLimit {
				return recent
			}
		}
	}
	return recent
}

func (a *app) loadListeningHistory() {
	generation := a.recentGeneration
	go func() {
		events, _ := readPlayStats()
		var tracks []music.Track
		seen := make(map[trackKey]bool)
		for i := len(events) - 1; i >= 0 && len(tracks) < recentLimit; i-- {
			e := events[i]
			key := trackKey{e.Source, e.TrackID}
			if seen[key] || e.Source == "" || e.TrackID == "" {
				continue
			}
			seen[key] = true
			tr := music.Track{Source: e.Source, ID: e.TrackID, Name: e.Title, Duration: e.Duration,
				Album: music.Album{ID: e.AlbumID, Name: e.Album, ImageURL: e.Cover}}
			for j, name := range e.Artists {
				artist := music.Artist{Name: name}
				if j < len(e.ArtistIDs) {
					artist.ID = e.ArtistIDs[j]
				}
				tr.Artists = append(tr.Artists, artist)
			}
			tracks = append(tracks, tr)
		}
		if len(tracks) == 0 {
			return
		}
		a.post(func() {
			if generation != a.recentGeneration {
				return // 清除记录期间完成的读取不能把旧记录放回来。
			}
			a.recentTracks = mergeRecent(a.recentTracks, tracks)
			if a.route.page == pageHome || a.route.page == pageRecent {
				bump(a.pageRev)
			}
		})
	}()
}

func (a *app) listeningHistory() []music.Track {
	var available []music.Track
	for _, tr := range a.recentTracks {
		if tr.Source == a.id {
			available = append(available, tr)
		}
	}
	// 插件返回的最近播放可以省略来源，入队前补齐，不能跟着浏览音源变化。
	for _, tr := range a.recent {
		if tr.Source == "" {
			tr.Source = a.id
		}
		if tr.Source == a.id {
			available = append(available, tr)
		}
	}
	return mergeRecent(available)
}
