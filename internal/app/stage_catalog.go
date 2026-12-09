package app

import (
	"crypto/sha256"
	"encoding/binary"
	"strconv"
)

// stageSongSeed 给随机选择一个稳定的种子：优先用歌词身份，其次播放项，
// 都没有时用音源和 ID 兜底。
func stageSongSeed(song stageSong) string {
	if song.key != "" {
		return song.key
	}
	if song.entry != 0 {
		return strconv.FormatUint(song.entry, 10)
	}
	if song.item != nil {
		return song.item.Source + "\x00" + song.item.ID
	}
	return ""
}

// randomStageChoice 按种子确定性取一个下标：同一首歌每次播放结果相同，
// 切走再切回来不会变。
// 取模依赖清单长度，因此增删样式会让已有歌曲的随机结果整体重排一次。
func randomStageChoice(song stageSong, salt string, n int) int {
	if n <= 0 {
		return -1
	}
	h := sha256.Sum256([]byte(stageSongSeed(song) + "\x00" + salt))
	return int(binary.BigEndian.Uint32(h[:4]) % uint32(n))
}

// randomStageStyle 统一使用渲染器的 ID，与手动选择的结果可直接比较。
func randomStageStyle(song stageSong) string {
	return stageStyleID(stageStyles[randomStageChoice(song, "style", len(stageStyles))].id)
}

// randomStageBackground 从内置背景里选一个；url 依赖用户自己的地址，
// 不参与随机。
func randomStageBackground(song stageSong) string {
	ids := make([]string, 0, len(stageBackgrounds))
	for _, b := range stageBackgrounds {
		if b.id != "url" {
			ids = append(ids, b.id)
		}
	}
	return ids[randomStageChoice(song, "background", len(ids))]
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
