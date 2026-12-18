package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/egoist/mygo"

	"mygo-music/internal/buildinfo"
	"mygo-music/internal/mcp"
)

// What coding agents see of the app, over MCP: the tools, prompts and
// instructions, which the bridge (ServeMCP) says itself without the app, and
// the app serves (agents.go). The text is for models: English, untranslated.

const agentInstructions = `MyGo Music is the music player on this computer: the user's local files, and whatever services their plugins add. These tools see and change what it plays.

- Results come with refs, such as "track:local:42" or "playlist:netease:123". Pass them back as they are to play, get_details, like or the playlist tools.
- To play something by name, search and pick the best match, or give play a query to play the top song found. For a mood or a genre, a playlist or an album usually fits better than one song.
- play replaces the queue unless mode says "next" (after the song playing) or "last" (the end of the queue).
- Only change what's playing when the user asks. Keep what you say about music short.`

// agentToolDefs are the tools, in the order agents list them.
var agentToolDefs = []mcp.Tool{
	tool("get_now_playing", "Now Playing", readOnly,
		`What MyGo Music is playing: the song, whether it's playing or paused, how far in, the line of lyrics being sung, the volume, shuffle and repeat, and the next few songs.`,
		`{"type":"object","properties":{}}`),
	tool("control_playback", "Control Playback", changes,
		`Play, pause, skip, go back, seek, set the volume, the speed, shuffle or repeat. Give any of the fields; they apply in this order: action, seek, volume, speed, shuffle, repeat. Answers what's playing after.`,
		`{"type":"object","properties":{
			"action":{"type":"string","enum":["play","pause","toggle","next","previous"],"description":"play resumes, toggle plays or pauses, next and previous skip"},
			"seek":{"type":"number","minimum":0,"description":"Seconds into the song to go to"},
			"volume":{"type":"integer","minimum":0,"maximum":100,"description":"Volume in percent"},
			"speed":{"type":"number","minimum":0.5,"maximum":3,"description":"Playback speed, as for podcasts and audiobooks; 1 is normal"},
			"shuffle":{"type":"boolean"},
			"repeat":{"type":"string","enum":["off","all","one"]}
		}}`),
	tool("sleep_timer", "Sleep Timer", changes,
		`Stop the music on a timer, as the app's sleep timer does: at a time in minutes, or at the end of the song or episode playing. Without an action it says how long is left.`,
		`{"type":"object","properties":{
			"action":{"type":"string","enum":["set","cancel","status"],"default":"status"},
			"minutes":{"type":"integer","minimum":1,"maximum":720,"description":"For set: how long from now"},
			"mode":{"type":"string","enum":["deadline","end_of_track"],"default":"deadline","description":"For set: pause at that time, or at the end of the track playing"}
		}}`),
	tool("search", "Search Music", readOnlyOpen,
		`Search the user's music sources (local files and plugins) for songs, albums, artists, playlists or podcasts. Each result has a ref to pass to play, get_details, like or the playlist tools. Without a source, searches every source that can, the one open in the app first.`,
		`{"type":"object","properties":{
			"query":{"type":"string","description":"What to look for: a title, an artist, or both"},
			"type":{"type":"string","enum":["tracks","albums","artists","playlists","shows"],"default":"tracks","description":"What kind of results; shows are podcasts"},
			"source":{"type":"string","description":"The id of a source to search, from list_sources"},
			"limit":{"type":"integer","minimum":1,"maximum":50,"default":10,"description":"Results per source"}
		},"required":["query"]}`),
	tool("play", "Play", changesOpen,
		`Play songs, an album, a playlist, an artist's top songs, a podcast's episodes or a station: now, after the song playing, or at the end of the queue. Give refs (from search, get_library, get_details or get_queue), or a query to play the best matching song.`,
		`{"type":"object","properties":{
			"refs":{"type":"array","items":{"type":"string"},"description":"Refs of songs to play in this order, or of one album, playlist, artist, show or station"},
			"query":{"type":"string","description":"Instead of refs: a song to search for and play, such as \"Bohemian Rhapsody Queen\""},
			"source":{"type":"string","description":"With query: the id of the source to search"},
			"mode":{"type":"string","enum":["now","next","last"],"default":"now","description":"now replaces the queue; next plays after the song playing; last adds to the end of the queue"},
			"shuffle":{"type":"boolean","description":"With mode now: play in a random order"}
		}}`),
	tool("get_queue", "Get the Queue", readOnly,
		`The queue in play order around the song playing: the two before it, it, and what's next. Positions are for edit_queue.`,
		`{"type":"object","properties":{
			"limit":{"type":"integer","minimum":1,"maximum":200,"default":20,"description":"How many songs after the one playing"}
		}}`),
	tool("edit_queue", "Edit the Queue", destructive,
		`Change the queue: jump to the song at a position, remove the songs at positions, or clear every song after the one playing. Positions are get_queue's.`,
		`{"type":"object","properties":{
			"action":{"type":"string","enum":["jump","remove","clear"]},
			"positions":{"type":"array","items":{"type":"integer","minimum":1},"description":"For jump, one position; for remove, any"}
		},"required":["action"]}`),
	tool("get_lyrics", "Get Lyrics", readOnlyOpen,
		`The lyrics of the song playing, or of a song by ref, with their times. The line being sung is marked with ▶.`,
		`{"type":"object","properties":{
			"ref":{"type":"string","description":"A song's ref; the song playing if left out"}
		}}`),
	tool("like", "Like a Song", idempotentChange,
		`Like or unlike a song or an episode, at its source: the song playing, or one by ref.`,
		`{"type":"object","properties":{
			"ref":{"type":"string","description":"A song's ref; the song playing if left out"},
			"liked":{"type":"boolean","default":true,"description":"false unlikes it"}
		}}`),
	tool("get_library", "Get the Library", readOnlyOpen,
		`The user's own music at a source: their playlists, liked songs, saved albums, stations, subscribed podcasts or the songs they played lately.`,
		`{"type":"object","properties":{
			"section":{"type":"string","enum":["playlists","liked","albums","stations","shows","recent"]},
			"source":{"type":"string","description":"The id of a source, from list_sources; the one open in the app if left out"},
			"offset":{"type":"integer","minimum":0,"default":0,"description":"For liked and albums: how many to skip"},
			"limit":{"type":"integer","minimum":1,"maximum":200,"default":50}
		},"required":["section"]}`),
	tool("get_details", "Get Details", readOnlyOpen,
		`Open an album, a playlist, an artist or a podcast by ref: what it is, and its songs or episodes, each with a ref. An artist's has their top songs and albums.`,
		`{"type":"object","properties":{
			"ref":{"type":"string"},
			"limit":{"type":"integer","minimum":1,"maximum":500,"default":100,"description":"How many songs or episodes"}
		},"required":["ref"]}`),
	tool("download", "Download for Offline", changesOpen,
		`Keep songs on this computer, as the app's Download buttons do, in the folder and quality set in its settings. Give refs of songs, or of one album or playlist for all of its songs, or a query to download the best matching song. Songs a source can't download are skipped.`,
		`{"type":"object","properties":{
			"refs":{"type":"array","items":{"type":"string"},"description":"Refs of songs, or of one album or playlist"},
			"query":{"type":"string","description":"Instead of refs: a song to search for and download"},
			"source":{"type":"string","description":"With query: the id of the source to search"}
		}}`),
	tool("get_downloads", "Get Downloads", readOnly,
		`What's downloading, and how it went: each download's song, state and progress, newest first.`,
		`{"type":"object","properties":{
			"limit":{"type":"integer","minimum":1,"maximum":100,"default":20,"description":"How many downloads to list"}
		}}`),
	tool("get_stats", "Listening Stats", readOnly,
		`How much the user listened on this computer in a period: the time, plays, songs, artists and active days, and what they played most. Kept only on this computer.`,
		`{"type":"object","properties":{
			"period":{"type":"string","enum":["today","week","month","year","all"],"default":"month"},
			"limit":{"type":"integer","minimum":1,"maximum":50,"default":5,"description":"How many of the top songs, artists, albums and sources"}
		}}`),
	tool("get_home", "What Home Recommends", readOnlyOpen,
		`What the app's Home page recommends at a source: its sections, such as daily mixes, with their songs', albums' and playlists' refs. Play them with the play tool's refs.`,
		`{"type":"object","properties":{
			"source":{"type":"string","description":"The id of a source, from list_sources; the one open in the app if left out"},
			"limit":{"type":"integer","minimum":1,"maximum":100,"default":20,"description":"How many items of each section"}
		}}`),
	tool("roam", "Mixed Radio", changes,
		`The station that plays songs from several sources in turn, as the app's Mixed Radio page does: its sources and stations, start it, refresh it, or leave it.`,
		`{"type":"object","properties":{
			"action":{"type":"string","enum":["status","start","refresh","stop"],"default":"status"}
		}}`),
	tool("get_related", "Related Songs", readOnlyOpen,
		`Songs like one, and other versions of it at its source, such as a live take or a remaster: refs to play or queue.`,
		`{"type":"object","properties":{
			"ref":{"type":"string","description":"A song's ref; the song playing if left out"},
			"which":{"type":"string","enum":["both","similar","alternatives"],"default":"both","description":"Songs like it, other versions of it, or both"},
			"limit":{"type":"integer","minimum":1,"maximum":100,"default":20}
		}}`),
	tool("get_comments", "Get Comments", readOnlyOpen,
		`What listeners said of a song: who, what and how many liked it, a page at a time.`,
		`{"type":"object","properties":{
			"ref":{"type":"string","description":"A song's ref; the song playing if left out"},
			"offset":{"type":"integer","minimum":0,"default":0},
			"limit":{"type":"integer","minimum":1,"maximum":100,"default":20}
		}}`),
	tool("plugins", "Sources", idempotentChange,
		`The source plugins and local files the app has, on or off, with their versions and who's signed in; turn one on or off as the Plugins page does. A source that's off disappears from the sidebar, though its songs stay.`,
		`{"type":"object","properties":{
			"action":{"type":"string","enum":["list","enable","disable"],"default":"list"},
			"source":{"type":"string","description":"For enable and disable: the id of the source, from list_sources"}
		}}`),
	tool("settings", "Sound and Look Settings", idempotentChange,
		`The app's sound and look preferences: the quality asked of sources, the download quality, the theme, evening out loudness, and crossfade and fades. Give any to change them; with none, it reads them. Changes reach the next song, and are kept across restarts.`,
		`{"type":"object","properties":{
			"quality":{"type":"string","enum":["standard","high","lossless"],"description":"What's asked of sources"},
			"downloadQuality":{"type":"string","enum":["","standard","high","lossless"],"description":"Downloads' default; empty follows the quality above"},
			"appearance":{"type":"string","enum":["system","light","dark"]},
			"normalize":{"type":"boolean","description":"Even out loudness by what each source measured"},
			"crossfade":{"type":"boolean"},
			"crossfadeSeconds":{"type":"number","minimum":1,"maximum":12,"description":"Crossfade length"},
			"playbackFade":{"type":"boolean","description":"Fade in when resuming, out before pausing"}
		}}`),
	tool("share_card", "Share Card", changesOpen,
		`Make a song's share card as a PNG, as the share sheet's card, with its cover, the lines being sung and its page's QR code, and save it in the folder for share images. It answers the file's path; the share sheet is closed again.`,
		`{"type":"object","properties":{
			"ref":{"type":"string","description":"The song, from search or get_library; defaults to the one playing"}
		}}`),
	tool("stage_video", "Export a Stage Video", changesOpen,
		`Export the song's stage video, as Export Now does, with the stage's look, into the folder for stage videos; it renders in the background and shows in the tasks. The first export may need the video encoder downloaded, which asks the user.`,
		`{"type":"object","properties":{
			"ref":{"type":"string","description":"The song, from search or get_library; defaults to the one playing"},
			"path":{"type":"string","description":"Where to save it; defaults to a name of its own in the stage video folder"},
			"portrait":{"type":"boolean","default":false,"description":"A 9:16 version for phones"}
		}}`),
	tool("upload", "Prepare an Upload", changesOpen,
		`Fill in the window's publish dialog for a video work's upload to Bilibili or Douyin. Publishing puts the song in front of everyone, so it's the user's click, never this tool's: an agent only stages the post and says what's missing (sign-in, an export, a title).`,
		`{"type":"object","properties":{
			"ref":{"type":"string","description":"The song's ref; its newest video work is used"},
			"path":{"type":"string","description":"The exported .mp4 instead of a ref"},
			"platform":{"type":"string","enum":["bilibili","douyin"]}
		},
		"required":["platform"]}`),
	tool("suggest_playlist", "Suggest a Playlist", changesOpen,
		`Ask the listener's own AI model which of their playlists fits a song, as the like button's suggestion does. It only answers the suggestion and its reason; putting the song in the playlist is the user's click, on the bar that shows it. Needs AI set up in Settings.`,
		`{"type":"object","properties":{
			"ref":{"type":"string","description":"The song, from search or get_library; defaults to the one playing"}
		}}`),
	tool("captions", "Captions", changesOpen,
		`An episode's captions: what was said lately, and whether they're on. Speech is written down on the device, never sent anywhere. Turning them on needs the model first, which downloads some hundreds of megabytes; ask for download, then on.`,
		`{"type":"object","properties":{
			"action":{"type":"string","enum":["status","download","on","off"],"default":"status"}
		}}`),
	tool("mv", "Music Videos", changesOpen,
		`A song's music videos: what's bound to it, what the two sources have, and switching Now Playing to the video. Watching needs the window and, for one source, the user signed in on the MV page.`,
		`{"type":"object","properties":{
			"action":{"type":"string","enum":["status","search","open","close"],"default":"status"},
			"ref":{"type":"string","description":"The song, from search or get_library; defaults to the one playing"},
			"query":{"type":"string","description":"For search: what to look for instead of the song"}
		}}`),
	tool("create_playlist", "Create a Playlist", changesOpen,
		`Make a playlist in the user's library, with songs if given: refs of songs, or of albums and playlists for all of their songs. It's made at the source of the songs, or else the one open in the app.`,
		`{"type":"object","properties":{
			"name":{"type":"string"},
			"tracks":{"type":"array","items":{"type":"string"},"description":"Refs of songs, albums or playlists, all of one source"},
			"source":{"type":"string","description":"The id of the source to make it at, from list_sources"}
		},"required":["name"]}`),
	tool("edit_playlist", "Edit a Playlist", destructiveOpen,
		`Change one of the user's own playlists: add songs, remove songs, or rename it.`,
		`{"type":"object","properties":{
			"playlist":{"type":"string","description":"The playlist's ref"},
			"add":{"type":"array","items":{"type":"string"},"description":"Refs of songs, albums or playlists to add"},
			"remove":{"type":"array","items":{"type":"string"},"description":"Refs of songs to take out"},
			"name":{"type":"string","description":"A new name"}
		},"required":["playlist"]}`),
	tool("list_sources", "List Sources", readOnly,
		`The sources music comes from, the user's local files and plugins: which is open in the app, who's signed in, and what each can do.`,
		`{"type":"object","properties":{}}`),
	tool("show_app", "Show MyGo Music", idempotentChange,
		`Bring MyGo Music's window to the front, opening Now Playing on its lyrics or queue if asked.`,
		`{"type":"object","properties":{
			"view":{"type":"string","enum":["main","now_playing","lyrics","queue"],"default":"main"}
		}}`),
}

// agentPrompts are slash commands an agent offers its user.
var agentPrompts = []mcp.Prompt{
	{
		Name: "vibe", Title: "Music for the Task",
		Description: "Put on music that suits what you're working on",
		Arguments:   []mcp.PromptArgument{{Name: "mood", Description: "How you want it to feel, such as calm, upbeat or focused"}},
	},
	{
		Name: "make_playlist", Title: "Make a Playlist",
		Description: "Build a playlist in MyGo Music around a theme",
		Arguments: []mcp.PromptArgument{
			{Name: "theme", Description: "What it's for, such as late-night debugging or 90s Britpop", Required: true},
			{Name: "songs", Description: "About how many songs, 20 if left out"},
		},
	},
	{
		Name: "whats_playing", Title: "What's Playing?",
		Description: "Hear about the song playing and its lyrics",
	},
}

// agentPrompt fills in a prompt.
func agentPrompt(name string, args map[string]string) (*mcp.PromptResult, error) {
	var text string
	switch name {
	case "vibe":
		mood := ""
		if m := strings.TrimSpace(args["mood"]); m != "" {
			mood = " The mood I want: " + m + "."
		}
		text = "Put on music in MyGo Music that suits what we're doing in this session." + mood +
			" First check get_now_playing: if something is playing that I may have chosen, ask before replacing it." +
			" Then find a playlist, an album or songs that fit, with search and get_library for my own playlists, and play it." +
			" Answer in one short line: what's on, and why it fits."
	case "make_playlist":
		theme := strings.TrimSpace(args["theme"])
		if theme == "" {
			return nil, errors.New("theme is required")
		}
		n := 20
		if v, err := strconv.Atoi(strings.TrimSpace(args["songs"])); err == nil && v > 0 {
			n = min(v, 200)
		}
		text = "Make a playlist in MyGo Music: " + theme + "." +
			" Find about " + strconv.Itoa(n) + " songs that fit, with several searches (artists, genres, moods), keeping only songs the results really have." +
			" Then create_playlist with a good name and the songs, list them for me briefly, and ask whether to play it."
	case "whats_playing":
		text = "What's playing in MyGo Music? Use get_now_playing and get_lyrics, then in a few lines tell me what the song is, who made it, and something worth knowing about it or its lyrics."
	default:
		return nil, errors.New("unknown prompt: " + name)
	}
	return &mcp.PromptResult{Messages: []mcp.PromptMessage{{Role: "user", Content: mcp.Text(text)}}}, nil
}

// agentServerDesc is the server as agents see it, without its tools' calls.

// appVersion is MyGo's version, or the one release.json records when this
// isn't a packaged build and the framework knows of none.
func appVersion() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return buildinfo.Version()
}
func agentServerDesc() mcp.Server {
	return mcp.Server{
		Info:         mcp.Implementation{Name: "mygo-music", Title: "MyGo Music", Version: appVersion()},
		Instructions: agentInstructions,
		Tools:        agentToolDefs,
		Prompts:      agentPrompts,
		GetPrompt:    agentPrompt,
	}
}

// The ways a tool behaves, as its annotations say.
var (
	readOnly         = mcp.Annotations{ReadOnlyHint: true, IdempotentHint: true}
	readOnlyOpen     = mcp.Annotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: true}
	changes          = mcp.Annotations{}
	changesOpen      = mcp.Annotations{OpenWorldHint: true}
	idempotentChange = mcp.Annotations{IdempotentHint: true, OpenWorldHint: true}
	destructive      = mcp.Annotations{DestructiveHint: true}
	destructiveOpen  = mcp.Annotations{DestructiveHint: true, OpenWorldHint: true}
)

func tool(name, title string, ann mcp.Annotations, desc, schema string) mcp.Tool {
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(schema)); err != nil {
		panic("tool " + name + ": " + err.Error())
	}
	ann.Title = title
	return mcp.Tool{Name: name, Title: title, Description: desc, InputSchema: json.RawMessage(compact.String()), Annotations: &ann}
}
