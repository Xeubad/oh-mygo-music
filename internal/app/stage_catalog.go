package app

import "mygo-music/internal/ai"

// stageStyleDescriptions 是给模型看的样式说明，按 Folia 源码
// （commit 2ac1f62）核对；改样式视觉或清单时同步更新，否则模型的
// 选择依据会过时。
var stageStyleDescriptions = map[string]string{
	"classic":  "Current line pops in word by word with glow, ripples and drift; the baseline style.",
	"partita":  "Split the line into staggered row chunks with side guide lines; words enter word by word.",
	"cadenza":  "Measure the whole line first, place every character, then light them up with a pulse.",
	"fume":     "Lay the lyrics out as an article; the camera moves through it while text types out.",
	"still":    "Static current line, no background; lowest resource use.",
	"cappella": "Lyrics become chat messages popping in one by one, with avatars and emoji.",
	"claddagh": "Lyrics run around a ring; the ring scrolls and its position can be adjusted.",
	"pendolo":  "Lyrics ride a clockwork mechanism: balance wheel and dials turn, a beat halo follows the drums.",
	"monet":    "Poster-like composition; lyrics scroll on a fixed rail with floating decor and a portrait.",
	"diorama":  "A 3D camera flies along a winding path; each line is staged text in the scene with cinematic shots.",
	"sonnet":   "Japanese MG lyric PV: poster frame and corner marks, cutting shots per line.",
	"tempera":  "Block composition: the frame splits into color blocks, lyrics laid out block by block.",
	"lumiere":  "Compile the song into a shot list with light-drawn lines, light positions and paragraph transitions.",
	"hanabi":   "Lyrics pop on bright color blocks; fireworks and stickers bloom along words, the camera rises shot by shot.",
	"nebbia":   "Write lyrics stroke by stroke on a fogged bus window; wipe the fog, droplets and spotlights follow.",
	"metaphor": "Metaballs and glyphs fuse into fluid ink with halftone screen and grain; shots cut hard.",
	"machi":    "3D town street; lyrics hang on signs, with an adjustable camera.",
}

var stageBackgroundDescriptions = map[string]string{
	"latent": "Cover-colored audio-reactive backdrop: dithering dots, mesh, or both.",
	"common": "Cover color plus a geometric ambience layer.",
	"monet":  "Cover image treated as an impressionist picture.",
	"nomand": "Paper-textured image effect with dithering.",
	"sora":   "Shader starfield with sparse stars.",
}

// stageBackgroundLabel 返回背景的显示名；未知 id 原样返回。
func stageBackgroundLabel(id string) string {
	for _, b := range stageBackgrounds {
		if b.id == id {
			return T(b.label)
		}
	}
	return id
}

// stageChoices 把宿主清单整理成模型可选的选项：classic 代表 Flow 的空
// ID，url 背景依赖用户自己的地址，都不交给模型。
func stageChoices() (styles, backgrounds []ai.StageChoice) {
	for _, s := range stageStyles {
		id := s.id
		if id == "" {
			id = "classic"
		}
		styles = append(styles, ai.StageChoice{ID: id, Label: s.label, Description: stageStyleDescriptions[id]})
	}
	for _, b := range stageBackgrounds {
		if b.id == "url" {
			continue
		}
		backgrounds = append(backgrounds, ai.StageChoice{ID: b.id, Label: b.label, Description: stageBackgroundDescriptions[b.id]})
	}
	return styles, backgrounds
}
