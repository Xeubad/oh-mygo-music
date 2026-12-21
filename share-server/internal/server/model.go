package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxTitleRunes      = 300
	maxArtistsRunes    = 500
	maxFieldRunes      = 300
	maxTemplateRunes   = 64
	maxStageStyleRunes = 128
	maxStageJSONBytes  = 32 * 1024
	maxDurationMs      = int64(24 * 60 * 60 * 1000)
	maxTimelineMs      = maxDurationMs * 2
	maxLyricLines      = 5000
	maxLyricTextRunes  = 2000
	maxWordRunes       = 200
	maxWordsPerLine    = 1000
	maxTotalWords      = 20000
	maxHotComments     = 100
	maxCommentRunes    = 1000
	maxTotalTextRunes  = 200000
	maxSelectedIndexes = 1000000
)

var (
	ErrInvalidMetadata     = errors.New("invalid metadata")
	ErrIdempotencyConflict = errors.New("idempotency key reused with different content")
	ErrTooManyShares       = errors.New("too many shares")
	ErrRevisionConflict    = errors.New("share revision has changed")
	ErrNotReady            = errors.New("share is not ready")
	ErrNotFound            = errors.New("share not found")
	ErrShareGone           = errors.New("share is no longer available")
	ErrUploadInProgress    = errors.New("share upload is already in progress")
	ErrAlreadyReady        = errors.New("share is already published")
	ErrCoverMismatch       = errors.New("cover hash does not match")
	ErrNotUploadable       = errors.New("share is not waiting for an upload")
)

// Metadata mirrors the desktop's share snapshot. Clip bounds are only
// meaningful when Mode is "clip".
type Metadata struct {
	Title               string       `json:"title"`
	Artists             string       `json:"artists"`
	SourceID            string       `json:"sourceId"`
	AccountID           string       `json:"accountId,omitempty"`
	TrackID             string       `json:"trackId"`
	PlaybackID          string       `json:"playbackId,omitempty"`
	Quality             string       `json:"quality"`
	Template            string       `json:"template"`
	CardSquare          bool         `json:"cardSquare"`
	DefaultView         string       `json:"defaultView,omitempty"`
	Mode                string       `json:"mode"`
	DurationMs          int64        `json:"durationMs"`
	Lyrics              []LyricLine  `json:"lyrics"`
	SelectedLineIndexes []int        `json:"selectedLineIndexes"`
	HotComments         []HotComment `json:"hotComments,omitempty"`
	ClipStartMs         int64        `json:"clipStartMs"`
	ClipEndMs           int64        `json:"clipEndMs"`
	SourceURL           string       `json:"sourceUrl,omitempty"`
	CoverHash           string       `json:"coverHash,omitempty"`
	// Create-only remote audio fields; never stored permanently or hashed into requestKey.
	AudioURL     string            `json:"audioUrl,omitempty"`
	AudioType    string            `json:"audioType,omitempty"`
	AudioHeaders map[string]string `json:"audioHeaders,omitempty"`
	// Stage appearance fields forwarded to the public listening stage.
	StageStyle      string          `json:"stageStyle,omitempty"`
	StageAppearance string          `json:"stageAppearance,omitempty"`
	StageTheme      json.RawMessage `json:"stageTheme,omitempty"`
	StageBg         string          `json:"stageBg,omitempty"`
	StageTuning     json.RawMessage `json:"stageTuning,omitempty"`
	StageBgTuning   json.RawMessage `json:"stageBgTuning,omitempty"`

	StageWaveStyle           string  `json:"stageWaveStyle,omitempty"`
	StageDisableNoLyricsWave bool    `json:"stageDisableNoLyricsWave,omitempty"`
	StageFontScale           float64 `json:"stageFontScale,omitempty"`
	StageIntensity           string  `json:"stageIntensity,omitempty"`
	StageLanguage            string  `json:"stageLanguage,omitempty"`
	StageBeatMode            string  `json:"stageBeatMode,omitempty"`
}

type LyricLine struct {
	Text        string      `json:"text"`
	Translation string      `json:"translation,omitempty"`
	AtMs        int64       `json:"atMs"`
	EndMs       int64       `json:"endMs"`
	Words       []LyricWord `json:"words,omitempty"`
	StageEndMs  int64       `json:"stageEndMs,omitempty"`
}

type LyricWord struct {
	Text    string `json:"text"`
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
}

type HotComment struct {
	Text   string `json:"text"`
	Author string `json:"author"`
	Likes  int    `json:"likes"`
}

func (m Metadata) Validate() error {
	if m.Mode != "full" && m.Mode != "clip" {
		return metadataError("mode must be full or clip")
	}
	if strings.TrimSpace(m.Title) == "" {
		return metadataError("title is required")
	}
	if utf8.RuneCountInString(m.Title) > maxTitleRunes {
		return metadataError("title is too long")
	}
	if utf8.RuneCountInString(m.Artists) > maxArtistsRunes {
		return metadataError("artists is too long")
	}
	for name, value := range map[string]string{
		"sourceId": m.SourceID, "accountId": m.AccountID, "trackId": m.TrackID, "playbackId": m.PlaybackID,
	} {
		if utf8.RuneCountInString(value) > maxFieldRunes {
			return metadataError(name + " is too long")
		}
	}
	for name, value := range map[string]string{
		"quality": m.Quality, "template": m.Template, "defaultView": m.DefaultView,
	} {
		if utf8.RuneCountInString(value) > maxTemplateRunes {
			return metadataError(name + " is too long")
		}
	}
	if m.DurationMs < 0 || m.DurationMs > maxDurationMs {
		return metadataError("durationMs is out of range")
	}
	if len(m.Lyrics) > maxLyricLines {
		return metadataError("too many lyric lines")
	}
	if len(m.SelectedLineIndexes) > maxSelectedIndexes {
		return metadataError("too many selected lyric indexes")
	}
	for _, index := range m.SelectedLineIndexes {
		if index < 0 || index > maxSelectedIndexes {
			return metadataError("selected lyric index is out of range")
		}
	}
	if len(m.HotComments) > maxHotComments {
		return metadataError("too many hot comments")
	}
	if len(m.SourceURL) > 2048 {
		return metadataError("sourceUrl is too long")
	}
	if len(m.CoverHash) > 128 {
		return metadataError("coverHash is too long")
	}
	if utf8.RuneCountInString(m.StageStyle) > maxStageStyleRunes {
		return metadataError("stageStyle is too long")
	}
	switch m.StageWaveStyle {
	case "", "aurora", "halo", "prism":
	default:
		return metadataError("stageWaveStyle is unsupported")
	}
	if m.StageFontScale != 0 && (m.StageFontScale < 0.5 || m.StageFontScale > 2) {
		return metadataError("stageFontScale is out of range")
	}
	switch m.StageIntensity {
	case "", "gentle", "standard", "lively":
	default:
		return metadataError("stageIntensity is unsupported")
	}
	switch m.StageLanguage {
	case "", "original", "translation":
	default:
		return metadataError("stageLanguage is unsupported")
	}
	switch m.StageBeatMode {
	case "", "on", "cached":
	default:
		return metadataError("stageBeatMode is unsupported")
	}
	switch m.StageAppearance {
	case "", "dark", "light":
	default:
		return metadataError("stageAppearance must be dark or light")
	}
	switch m.StageBg {
	case "", "latent", "common", "monet", "nomand", "sora", "url":
	default:
		return metadataError("stageBg is unsupported")
	}
	for name, raw := range map[string]json.RawMessage{
		"stageTheme": m.StageTheme, "stageTuning": m.StageTuning, "stageBgTuning": m.StageBgTuning,
	} {
		if err := validateJSONObject(name, raw); err != nil {
			return err
		}
	}
	if m.Mode == "clip" {
		if m.DurationMs <= 0 {
			return metadataError("clip shares need the song duration")
		}
		if m.ClipStartMs < 0 || m.ClipEndMs <= m.ClipStartMs {
			return metadataError("clip range is invalid")
		}
		if m.ClipEndMs > m.DurationMs+1 {
			return metadataError("clip range exceeds the song duration")
		}
	}

	totalWords, totalRunes := 0, 0
	for index, line := range m.Lyrics {
		label := fmt.Sprintf("lyrics[%d]", index)
		if line.AtMs < 0 || line.EndMs < 0 || line.EndMs < line.AtMs {
			return metadataError(label + " has invalid timing")
		}
		if line.AtMs > maxTimelineMs || line.EndMs > maxTimelineMs ||
			line.StageEndMs < 0 || line.StageEndMs > maxTimelineMs {
			return metadataError(label + " timing is out of range")
		}
		lineRunes := utf8.RuneCountInString(line.Text)
		translationRunes := utf8.RuneCountInString(line.Translation)
		if lineRunes > maxLyricTextRunes || translationRunes > maxLyricTextRunes {
			return metadataError(label + " text is too long")
		}
		totalRunes += lineRunes + translationRunes
		if len(line.Words) > maxWordsPerLine {
			return metadataError(label + " has too many words")
		}
		for _, word := range line.Words {
			if word.StartMs < 0 || word.EndMs < 0 || word.EndMs < word.StartMs ||
				word.StartMs > maxTimelineMs || word.EndMs > maxTimelineMs {
				return metadataError(label + " word timing is invalid")
			}
			if utf8.RuneCountInString(word.Text) > maxWordRunes {
				return metadataError(label + " word is too long")
			}
			totalWords++
			totalRunes += utf8.RuneCountInString(word.Text)
		}
	}
	for index, comment := range m.HotComments {
		commentRunes := utf8.RuneCountInString(comment.Text)
		authorRunes := utf8.RuneCountInString(comment.Author)
		if commentRunes > maxCommentRunes || authorRunes > maxFieldRunes {
			return metadataError(fmt.Sprintf("hotComments[%d] is too long", index))
		}
		totalRunes += commentRunes + authorRunes
	}
	if totalWords > maxTotalWords || totalRunes > maxTotalTextRunes {
		return metadataError("share snapshot is too large")
	}
	return nil
}

func metadataError(message string) error {
	return fmt.Errorf("%w: %s", ErrInvalidMetadata, message)
}

// requestKey is the stable identity used by reuse and idempotent retries. It
// normalises collections and ignores clip fields on full-song snapshots.
func requestKey(m Metadata) string {
	type word struct {
		Text    string `json:"text"`
		StartMs int64  `json:"startMs"`
		EndMs   int64  `json:"endMs"`
	}
	type line struct {
		Text        string `json:"text"`
		Translation string `json:"translation"`
		AtMs        int64  `json:"atMs"`
		EndMs       int64  `json:"endMs"`
		Words       []word `json:"words,omitempty"`
		StageEndMs  int64  `json:"stageEndMs"`
	}
	type comment struct {
		Text   string `json:"text"`
		Author string `json:"author"`
		Likes  int    `json:"likes"`
	}
	type canonical struct {
		Title               string          `json:"title"`
		Artists             string          `json:"artists"`
		SourceID            string          `json:"sourceId"`
		AccountID           string          `json:"accountId"`
		TrackID             string          `json:"trackId"`
		PlaybackID          string          `json:"playbackId"`
		Quality             string          `json:"quality"`
		Template            string          `json:"template"`
		CardSquare          bool            `json:"cardSquare"`
		DefaultView         string          `json:"defaultView"`
		Mode                string          `json:"mode"`
		DurationMs          int64           `json:"durationMs"`
		Lyrics              []line          `json:"lyrics"`
		SelectedLineIndexes []int           `json:"selectedLineIndexes"`
		HotComments         []comment       `json:"hotComments,omitempty"`
		ClipStartMs         int64           `json:"clipStartMs"`
		ClipEndMs           int64           `json:"clipEndMs"`
		SourceURL           string          `json:"sourceUrl"`
		CoverHash           string          `json:"coverHash"`
		StageStyle          string          `json:"stageStyle,omitempty"`
		StageAppearance     string          `json:"stageAppearance,omitempty"`
		StageTheme          json.RawMessage `json:"stageTheme,omitempty"`
		StageBg             string          `json:"stageBg,omitempty"`
		StageTuning         json.RawMessage `json:"stageTuning,omitempty"`
		StageBgTuning       json.RawMessage `json:"stageBgTuning,omitempty"`

		StageWaveStyle           string  `json:"stageWaveStyle,omitempty"`
		StageDisableNoLyricsWave bool    `json:"stageDisableNoLyricsWave,omitempty"`
		StageFontScale           float64 `json:"stageFontScale,omitempty"`
		StageIntensity           string  `json:"stageIntensity,omitempty"`
		StageLanguage            string  `json:"stageLanguage,omitempty"`
		StageBeatMode            string  `json:"stageBeatMode,omitempty"`
	}

	sanitized := sanitizeMetadata(m)
	snapshot := canonical{
		Title: sanitized.Title, Artists: sanitized.Artists, SourceID: sanitized.SourceID, AccountID: sanitized.AccountID,
		TrackID: sanitized.TrackID, PlaybackID: sanitized.PlaybackID, Quality: sanitized.Quality, Template: sanitized.Template,
		CardSquare: sanitized.CardSquare, DefaultView: sanitized.DefaultView, Mode: sanitized.Mode,
		DurationMs: sanitized.DurationMs, ClipStartMs: sanitized.ClipStartMs, ClipEndMs: sanitized.ClipEndMs,
		SourceURL: sanitized.SourceURL, CoverHash: sanitized.CoverHash,
		StageStyle: sanitized.StageStyle, StageAppearance: sanitized.StageAppearance,
		StageTheme: sanitized.StageTheme, StageBg: sanitized.StageBg,
		StageTuning: sanitized.StageTuning, StageBgTuning: sanitized.StageBgTuning,
		StageWaveStyle: sanitized.StageWaveStyle, StageDisableNoLyricsWave: sanitized.StageDisableNoLyricsWave,
		StageFontScale: sanitized.StageFontScale, StageIntensity: sanitized.StageIntensity,
		StageLanguage: sanitized.StageLanguage, StageBeatMode: sanitized.StageBeatMode,
	}
	if snapshot.Mode != "clip" {
		snapshot.ClipStartMs, snapshot.ClipEndMs = 0, 0
	}
	snapshot.Lyrics = make([]line, 0, len(m.Lyrics))
	for _, source := range m.Lyrics {
		projected := line{
			Text: source.Text, Translation: source.Translation,
			AtMs: source.AtMs, EndMs: source.EndMs, StageEndMs: source.StageEndMs,
		}
		for _, sourceWord := range source.Words {
			projected.Words = append(projected.Words, word{
				Text: sourceWord.Text, StartMs: sourceWord.StartMs, EndMs: sourceWord.EndMs,
			})
		}
		snapshot.Lyrics = append(snapshot.Lyrics, projected)
	}
	snapshot.SelectedLineIndexes = append([]int{}, m.SelectedLineIndexes...)
	for _, source := range m.HotComments {
		snapshot.HotComments = append(snapshot.HotComments, comment{
			Text: source.Text, Author: source.Author, Likes: source.Likes,
		})
	}
	data, _ := json.Marshal(snapshot)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// PublicShare is what a listener's browser may see. It deliberately contains
// no account, source, playback, quality, or cover-hash fields.
type PublicShare struct {
	ID              string          `json:"id"`
	Title           string          `json:"title"`
	Artists         string          `json:"artists"`
	Template        string          `json:"template,omitempty"`
	CardSquare      bool            `json:"cardSquare"`
	DefaultView     string          `json:"defaultView,omitempty"`
	Mode            string          `json:"mode"`
	DurationMs      int64           `json:"durationMs"`
	HasCover        bool            `json:"hasCover"`
	Lyrics          []PublicLyric   `json:"lyrics"`
	HotComments     []HotComment    `json:"hotComments,omitempty"`
	ExpiresAt       string          `json:"expiresAt"`
	StageStyle      string          `json:"stageStyle,omitempty"`
	StageAppearance string          `json:"stageAppearance,omitempty"`
	StageTheme      json.RawMessage `json:"stageTheme,omitempty"`
	StageBg         string          `json:"stageBg,omitempty"`
	StageTuning     json.RawMessage `json:"stageTuning,omitempty"`
	StageBgTuning   json.RawMessage `json:"stageBgTuning,omitempty"`

	StageWaveStyle           string  `json:"stageWaveStyle,omitempty"`
	StageDisableNoLyricsWave bool    `json:"stageDisableNoLyricsWave,omitempty"`
	StageFontScale           float64 `json:"stageFontScale,omitempty"`
	StageIntensity           string  `json:"stageIntensity,omitempty"`
	StageLanguage            string  `json:"stageLanguage,omitempty"`
	StageBeatMode            string  `json:"stageBeatMode,omitempty"`
}

type PublicLyric struct {
	Text        string      `json:"text"`
	Translation string      `json:"translation,omitempty"`
	AtMs        int64       `json:"atMs"`
	EndMs       int64       `json:"endMs"`
	Words       []LyricWord `json:"words,omitempty"`
	StageEndMs  int64       `json:"stageEndMs,omitempty"`
}

func publicShareFor(share Share) PublicShare {
	m := share.Metadata
	duration := share.DurationMs
	if m.Mode == "clip" {
		if duration <= 0 {
			duration = m.ClipEndMs - m.ClipStartMs
		}
	} else if duration <= 0 {
		duration = m.DurationMs
	}
	if duration < 0 {
		duration = 0
	}
	comments := make([]HotComment, len(m.HotComments))
	copy(comments, m.HotComments)
	if len(comments) == 0 {
		comments = nil
	}
	return PublicShare{
		ID: share.ID, Title: m.Title, Artists: m.Artists, Template: m.Template,
		CardSquare: m.CardSquare, DefaultView: m.DefaultView, Mode: m.Mode,
		DurationMs: duration, HasCover: share.HasCover,
		Lyrics: projectLyrics(m, duration), HotComments: comments,
		ExpiresAt:       share.ExpiresAt.UTC().Format(time.RFC3339),
		StageStyle:      m.StageStyle,
		StageAppearance: m.StageAppearance,
		StageTheme:      compactJSONObject(m.StageTheme),
		StageBg:         sanitizeStageBg(m.StageBg),
		StageTuning:     compactJSONObject(m.StageTuning),
		StageBgTuning:   compactJSONObject(m.StageBgTuning),
		StageWaveStyle:  m.StageWaveStyle, StageDisableNoLyricsWave: m.StageDisableNoLyricsWave,
		StageFontScale: m.StageFontScale, StageIntensity: m.StageIntensity,
		StageLanguage: m.StageLanguage, StageBeatMode: m.StageBeatMode,
	}
}

func projectLyrics(m Metadata, duration int64) []PublicLyric {
	out := make([]PublicLyric, 0, len(m.Lyrics))
	clip := m.Mode == "clip"
	clipStart := m.ClipStartMs
	for _, line := range m.Lyrics {
		if strings.TrimSpace(line.Text) == "" && strings.TrimSpace(line.Translation) == "" {
			continue
		}
		at, end, stage := line.AtMs, line.EndMs, line.StageEndMs
		if clip {
			at -= clipStart
			end -= clipStart
			if stage > 0 {
				stage -= clipStart
			}
			if end <= 0 || at >= duration {
				continue
			}
			if at < 0 {
				at = 0
			}
			if end > duration {
				end = duration
			}
			if end <= at {
				continue
			}
			if stage < at {
				stage = at
			}
			if stage > duration {
				stage = duration
			}
		}
		projected := PublicLyric{
			Text: line.Text, Translation: line.Translation, AtMs: at, EndMs: end,
		}
		if stage > at {
			projected.StageEndMs = stage
		}
		for _, word := range line.Words {
			start, wordEnd := word.StartMs, word.EndMs
			if clip {
				start -= clipStart
				wordEnd -= clipStart
				if wordEnd <= 0 || start >= duration {
					continue
				}
				if start < 0 {
					start = 0
				}
				if wordEnd > duration {
					wordEnd = duration
				}
				if wordEnd <= start {
					continue
				}
			}
			projected.Words = append(projected.Words, LyricWord{
				Text: word.Text, StartMs: start, EndMs: wordEnd,
			})
		}
		out = append(out, projected)
	}
	return out
}

func validateJSONObject(name string, raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if len(trimmed) > maxStageJSONBytes {
		return metadataError(name + " is too large")
	}
	var obj map[string]any
	if err := json.Unmarshal(trimmed, &obj); err != nil || obj == nil {
		return metadataError(name + " must be a JSON object")
	}
	return nil
}

func compactJSONObject(raw json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var obj map[string]any
	if err := json.Unmarshal(trimmed, &obj); err != nil || obj == nil {
		return nil
	}
	data, err := json.Marshal(obj)
	if err != nil {
		return nil
	}
	return data
}

func sanitizeStageBg(bg string) string {
	switch bg {
	case "latent", "common", "monet", "nomand", "sora":
		return bg
	case "url":
		return "latent"
	default:
		return ""
	}
}

// sanitizeMetadata strips transient create-only remote audio hints and normalizes
// stage fields before persistence and requestKey hashing.
func sanitizeMetadata(m Metadata) Metadata {
	m.AudioURL = ""
	m.AudioType = ""
	m.AudioHeaders = nil
	m.StageBg = sanitizeStageBg(m.StageBg)
	m.StageTheme = compactJSONObject(m.StageTheme)
	m.StageTuning = compactJSONObject(m.StageTuning)
	m.StageBgTuning = compactJSONObject(m.StageBgTuning)
	return m
}
