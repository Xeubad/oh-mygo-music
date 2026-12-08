package app

import "mygo-music/internal/ai"

// stageStyleDescriptions 是给模型看的样式说明：先写适合的曲风与情绪，
// 再补一句视觉特征，让模型按歌曲内容匹配而不是按画面偏好选择。
// 按 Folia 源码（commit 2ac1f62）核对；改样式视觉或清单时同步更新，
// 否则模型的选择依据会过时。
var stageStyleDescriptions = map[string]string{
	"classic":  "Word-by-word pop with glow, ripples and drift. Fits mainstream pop, rock and ballads; the safe default when no other style is clearly better.",
	"partita":  "Staggered row chunks with side guide lines, words entering one by one. Fits indie, alternative and electronic pop with clear rhythmic phrasing.",
	"cadenza":  "Whole-line measurement, then character-by-character ignition with a pulse. Fits emotional ballads and R&B with big vocal moments.",
	"fume":     "Article layout with typewriter text while the camera moves through it. Fits folk, singer-songwriter and narrative slow songs.",
	"still":    "Static current line with no background; the lightest option. Fits ambient, instrumental, spoken word, quiet listening or low-end hardware.",
	"cappella": "Chat messages popping in with avatars and emoji. Fits humorous, playful, meme-like and anime or vocaloid tracks.",
	"claddagh": "Lyrics run around a scrolling ring with an adjustable position. Fits loop-driven electronic, ambient and slow-groove tracks.",
	"pendolo":  "Clockwork mechanism with turning dials and a beat halo on the drums. Fits dance, disco, funk and other beat-driven tracks.",
	"monet":    "Poster-like composition with a fixed lyric rail and floating decor. Fits jazz, chanson, vintage pop and artistic tracks.",
	"diorama":  "3D camera flying along a winding path with staged text. Fits epic, cinematic, rock and concept-album tracks.",
	"sonnet":   "Japanese MG lyric PV with poster frame, corner marks and per-line cuts. Fits J-pop, anime themes and Japanese rock.",
	"tempera":  "Block composition splitting the frame into color blocks with block-by-block lyrics. Fits indie pop, synth-pop and design-forward tracks.",
	"lumiere":  "Compiled shot list with light-drawn lines and paragraph transitions. Fits electronic, synthwave, ambient and live-feeling tracks.",
	"hanabi":   "Lyrics pop on bright color blocks with fireworks, stickers and a rising camera. Fits upbeat, summer, idol and party tracks.",
	"nebbia":   "Lyrics written stroke by stroke on a fogged window, with droplets and spotlights. Fits rainy-night, sad, slow and lonely urban songs.",
	"metaphor": "Fluid ink and halftone grain with hard cuts. Fits experimental, avant-garde, rap and bass-heavy tracks.",
	"machi":    "3D town street with lyrics on signs and an adjustable camera. Fits city pop, retro and night-drive tracks.",
}

var stageBackgroundDescriptions = map[string]string{
	"latent": "Cover-colored audio-reactive backdrop with dithering dots or mesh. The default for most songs, especially rhythmic ones.",
	"common": "Cover color plus a geometric ambience layer. Fits clean, minimal and electronic tracks.",
	"monet":  "Impressionist treatment of the cover. Fits classical, jazz, art-pop and slow songs.",
	"nomand": "Paper-textured image effect with dithering. Fits folk, acoustic and vintage tracks.",
	"sora":   "Shader starfield with sparse stars. Fits ambient, electronic, night and epic tracks.",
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
