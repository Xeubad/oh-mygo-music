package app

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"mygo-music/internal/ai"
	"mygo-music/internal/music"
)

// AI 搜索的预算：一次查询最多几个关键词、每个源展开几个歌单、总共多少首。
// 歌单展开是最重的请求（一个歌单可能分几次拉详情），所以上限写死。
const (
	aiSearchMaxKeywords  = 4
	aiSearchMaxPlaylists = 2
	aiSearchMaxTracks    = 120
	aiSearchEnough       = 12 // 当前源到这个数就不再扩源
	aiSearchTimeout      = 90 * time.Second
)

type aiSearchStage int

const (
	aiSearchThinking aiSearchStage = iota
	aiSearchSearching
	aiSearchDone
)

// aiSourcePhase is how far one source has got in an AI search.
type aiSourcePhase int

const (
	aiSourceQueued aiSourcePhase = iota
	aiSourceSearching
	aiSourceExpanding
	aiSourceDone
)

// aiSourceProgress is one source's share of the search process: the phase it
// is in, the playlists it picked, and the tracks they gave.
type aiSourceProgress struct {
	id        string
	phase     aiSourcePhase
	playlists []music.Playlist
	tracks    int
}

// aiProgressReport tells the page how a source is getting on. 它在各源的
// goroutine 里调用，回调自己回到主线程。
type aiProgressReport func(id string, phase aiSourcePhase, playlists []music.Playlist, tracks int)

// aiSearchState is one AI search, from the description to the tracks.
type aiSearchState struct {
	query    string
	stage    aiSearchStage
	keywords []string
	sources  []*aiSourceProgress // 搜索过程，按实际询问顺序排列
	tracks   []music.Track
	filter   string // 按来源查看时留下的源 ID，"" 表示全部
	err      string
	cancel   context.CancelFunc
}

// aiReady says whether the model can be asked at all.
func (a *app) aiReady() bool {
	return a.settings.AIBaseURL != "" && a.settings.AIModel != ""
}

// startAISearch runs one AI search for query and shows its page. 模型只负责
// 拆词，曲目一律来自插件搜索与歌单展开，模型不产生任何曲目 ID。
func (a *app) startAISearch(query string) {
	query = strings.TrimSpace(query)
	if query == "" || !a.aiReady() {
		return
	}
	if a.aiSearch != nil && a.aiSearch.cancel != nil {
		a.aiSearch.cancel()
	}
	st := &aiSearchState{query: query, stage: aiSearchThinking}
	a.aiSearch = st
	a.open(route{page: pageAISearch, query: query})

	ctx, cancel := context.WithTimeout(context.Background(), aiSearchTimeout)
	st.cancel = cancel
	client := newAIClient(a.aiConfig(false))
	// 主线程的源列表与当前源在这里取快照，后面的 goroutine 不再读 app。
	current := a.id
	libs := append([]*library(nil), a.libs...)
	// 过程列表的顺序与搜索顺序一致：当前来源在前，其它来源随后。
	for _, lib := range libs {
		if lib.can("search") && lib.id == current {
			st.sources = append(st.sources, &aiSourceProgress{id: lib.id})
		}
	}
	for _, lib := range libs {
		if lib.can("search") && lib.id != current {
			st.sources = append(st.sources, &aiSourceProgress{id: lib.id})
		}
	}
	report := func(id string, phase aiSourcePhase, playlists []music.Playlist, tracks int) {
		a.post(func() {
			if a.aiSearch != st {
				return
			}
			for _, src := range st.sources {
				if src.id == id {
					src.phase, src.playlists, src.tracks = phase, playlists, tracks
				}
			}
		})
	}

	go func() {
		defer cancel()
		terms, err := ai.Keywords(ctx, client, query)
		if err != nil {
			a.post(func() {
				if a.aiSearch != st {
					return
				}
				st.err = aiSearchError(err)
			})
			return
		}
		if len(terms) > aiSearchMaxKeywords {
			terms = terms[:aiSearchMaxKeywords]
		}
		a.post(func() {
			if a.aiSearch != st {
				return
			}
			st.keywords, st.stage = terms, aiSearchSearching
		})
		tracks := a.aiSearchPlaylists(ctx, current, libs, terms, report)
		a.post(func() {
			if a.aiSearch != st {
				return
			}
			st.tracks, st.stage = tracks, aiSearchDone
		})
	}()
}

// aiSearchPlaylists asks the current source first, then the others only when
// its playlists did not yield enough tracks. 这是渐进式：慢源不拖累首屏。
func (a *app) aiSearchPlaylists(ctx context.Context, current string, libs []*library, terms []string, report aiProgressReport) []music.Track {
	var first, rest []*library
	for _, lib := range libs {
		if !lib.can("search") {
			continue
		}
		if lib.id == current {
			first = append(first, lib)
		} else {
			rest = append(rest, lib)
		}
	}
	tracks := a.playlistsFor(ctx, first, terms, report)
	if len(tracks) >= aiSearchEnough || ctx.Err() != nil {
		return dedupeAITracks(tracks)
	}
	tracks = append(tracks, a.playlistsFor(ctx, rest, terms, report)...)
	return dedupeAITracks(tracks)
}

// playlistsFor searches the terms on each source at once; one slow source
// never holds up the others.
func (a *app) playlistsFor(ctx context.Context, libs []*library, terms []string, report aiProgressReport) []music.Track {
	if len(libs) == 0 {
		return nil
	}
	parts := make([][]music.Track, len(libs))
	var wg sync.WaitGroup
	for i, lib := range libs {
		wg.Add(1)
		go func(i int, lib *library) {
			defer wg.Done()
			parts[i] = a.playlistsFromLib(ctx, lib, terms, report)
		}(i, lib)
	}
	wg.Wait()
	var tracks []music.Track
	for _, part := range parts {
		tracks = append(tracks, part...)
	}
	return tracks
}

// playlistsFromLib collects playlists for every term, ranks them, and expands
// the best one or two. 不能展开的源只贡献歌单名，不贡献曲目。
func (a *app) playlistsFromLib(ctx context.Context, lib *library, terms []string, report aiProgressReport) []music.Track {
	report(lib.id, aiSourceSearching, nil, 0)
	var found []music.Playlist
	for _, term := range terms {
		if ctx.Err() != nil {
			return nil
		}
		res, err := answered(lib.src.Search(term, music.SearchPlaylists, 0))
		if err != nil || res == nil {
			continue
		}
		found = append(found, res.Playlists...)
	}
	found = rankAIPlaylists(found, terms)
	if len(found) > aiSearchMaxPlaylists {
		found = found[:aiSearchMaxPlaylists]
	}
	if !lib.can("playlist") {
		report(lib.id, aiSourceDone, found, 0)
		return nil
	}
	report(lib.id, aiSourceExpanding, found, 0)
	var tracks []music.Track
	for _, pl := range found {
		if ctx.Err() != nil || len(tracks) >= aiSearchMaxTracks {
			break
		}
		full, err := lib.src.Playlist(pl.ID)
		if err != nil || full == nil {
			continue
		}
		for i := range full.Tracks {
			// 源没写自己的 ID 时补上，播放和去重都要用它。
			if full.Tracks[i].Source == "" {
				full.Tracks[i].Source = lib.id
			}
		}
		tracks = append(tracks, full.Tracks...)
	}
	report(lib.id, aiSourceDone, found, len(tracks))
	return tracks
}

// officialOwner 是服务方自建歌单的标记。源码里用转义写，代码中不出现中文
// 字符串（见 internal/i18n 的约束）；歌单 Owner 是平台数据，只做包含判断。
var officialOwner = "\u5b98\u65b9"

// rankAIPlaylists puts the playlists whose names carry a term first, then the
// official ones. 曲目数只作弱信号，免得大杂烩压过名称精确的歌单。
func rankAIPlaylists(list []music.Playlist, terms []string) []music.Playlist {
	seen := map[string]bool{}
	unique := make([]music.Playlist, 0, len(list))
	for _, pl := range list {
		if pl.ID == "" || seen[pl.ID] {
			continue
		}
		seen[pl.ID] = true
		unique = append(unique, pl)
	}
	score := func(pl music.Playlist) int {
		n := 0
		name := strings.ToLower(pl.Name)
		for _, term := range terms {
			if term != "" && strings.Contains(name, strings.ToLower(term)) {
				n += 3
			}
		}
		owner := strings.ToLower(pl.Owner)
		if strings.Contains(owner, officialOwner) || strings.Contains(owner, "apple music") {
			n += 2
		}
		if pl.TrackCount > 0 {
			n += min(pl.TrackCount, 200) / 100
		}
		return n
	}
	sort.SliceStable(unique, func(i, j int) bool { return score(unique[i]) > score(unique[j]) })
	return unique
}

// dedupeAITracks keeps the first of each (source, id): 同名不同源是两首歌。
func dedupeAITracks(tracks []music.Track) []music.Track {
	seen := map[string]bool{}
	out := make([]music.Track, 0, len(tracks))
	for _, t := range tracks {
		if t.ID == "" {
			continue
		}
		key := t.Source + "\x00" + t.ID
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, t)
		if len(out) >= aiSearchMaxTracks {
			break
		}
	}
	return out
}

// aiSearchError keeps the model's failure short and readable in the page.
func aiSearchError(err error) string {
	msg := err.Error()
	if r := []rune(msg); len(r) > 160 {
		msg = string(r[:160]) + "…"
	}
	return msg
}
