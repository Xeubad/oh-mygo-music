package player

import (
	"io"
	"os"
	"time"
)

// AnalyzeStageLevels 解码整首音频，按 fps 返回每一帧的 24 段电平。
//
// 导出实例不播放音频，没法用 StageLevelsAt 读实时环形缓冲；这里把同一套
// FFT、加窗和频段边界用在整首歌上，画面里的频谱律动和播放时一致。
// duration 决定输出帧数，短于音频的补最后一帧，长于音频的截断。
func AnalyzeStageLevels(path string, fps int, duration time.Duration) ([][Bands]float32, error) {
	if fps <= 0 {
		fps = 30
	}
	total := int((duration*time.Duration(fps) + time.Second - 1) / time.Second)
	if total <= 0 {
		return nil, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	dl := opened(file, info.Size())
	s, err := openStream(dl, 0)
	if err != nil {
		dl.Close()
		return nil, err
	}
	defer s.Close()

	rate := s.SampleRate()
	if rate <= 0 {
		return make([][Bands]float32, total), nil
	}
	spec := newSpectrum(rate)
	levels := make([][Bands]float32, total)
	step := float64(rate) / float64(fps)
	channels := max(s.Channels(), 1)
	frame := int64(0)
	next := 0
	buf := make([]float32, 8192)
	doubled := make([]float32, 0, len(buf)*2)
	for {
		n, readErr := s.Read(buf)
		if n > 0 {
			stereo := buf[:n]
			if channels == 1 {
				// spectrum 按交错立体声取样；单声道复制成两路，频段才对得上。
				doubled = doubled[:0]
				for _, v := range stereo {
					doubled = append(doubled, v, v)
				}
				spec.feed(frame, doubled)
				frame += int64(n)
			} else {
				spec.feed(frame, stereo)
				frame += int64(n / 2)
			}
			for next < total && float64(frame) >= float64(next)*step {
				if bands, ok := spec.at(int64(float64(next) * step)); ok {
					levels[next] = bands
				}
				next++
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, readErr
		}
	}
	// 音频比视频短时重复最后一帧，不能留下突然变黑的尾巴。
	if next > 0 && next < total {
		last := levels[next-1]
		for i := next; i < total; i++ {
			levels[i] = last
		}
	}
	return levels, nil
}
