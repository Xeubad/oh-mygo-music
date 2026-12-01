//go:build windows

package app

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
)

// 系统声音来源：WASAPI 共享模式回环，读默认播放端点的输出混音。它不改
// 系统默认设备，也不按进程隔离：MyGo 自己播放时会混进同一路。一次采集
// 在采集 goroutine 内建好 COM、释放干净，不后台常驻。

const (
	// 回环缓冲长度，100ns 为单位：100ms 够摊平调度抖动，又不延迟太久。
	loopbackBufferDuration = 1000000 // 100ms
	// 轮询间隔：没有新数据就睡一会儿，取消最迟在一个间隔后生效。
	loopbackPoll = 20 * time.Millisecond
)

type loopbackCapture struct{}

// newLoopbackCapture 返回系统输出回环采集器；设备是否可用要到 Capture
// 真正打开端点时才知道。
func newLoopbackCapture() (audioCapture, error) {
	return &loopbackCapture{}, nil
}

// Capture 读默认播放端点的输出混音，直到凑够 seconds。它锁定一个 OS 线程
// 完成 COM 的初始化与释放，取消时在轮询间隔内退出并停止端点。
func (c *loopbackCapture) Capture(ctx context.Context, seconds int, progress func(float32)) ([]float32, int, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := initLoopbackCOM(); err != nil {
		return nil, 0, fmt.Errorf("%w: %v", errRecognitionSystem, err)
	}
	defer ole.CoUninitialize()

	var enumerator *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &enumerator); err != nil {
		return nil, 0, wrapSystemAudio("no device enumerator", err)
	}
	defer releaseCOM(enumerator)

	var device *wca.IMMDevice
	if err := enumerator.GetDefaultAudioEndpoint(wca.ERender, wca.EConsole, &device); err != nil {
		return nil, 0, wrapSystemAudio("no playback endpoint", err)
	}
	defer releaseCOM(device)

	var client *wca.IAudioClient
	if err := device.Activate(wca.IID_IAudioClient, wca.CLSCTX_ALL, nil, &client); err != nil {
		return nil, 0, wrapSystemAudio("no audio client", err)
	}
	defer releaseCOM(client)

	var raw *wca.WAVEFORMATEX
	if err := client.GetMixFormat(&raw); err != nil {
		return nil, 0, wrapSystemAudio("no mix format", err)
	}
	defer ole.CoTaskMemFree(uintptr(unsafe.Pointer(raw)))
	format, err := loopbackMixFormat(raw)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", errRecognitionSystem, err)
	}
	if err := client.Initialize(wca.AUDCLNT_SHAREMODE_SHARED, wca.AUDCLNT_STREAMFLAGS_LOOPBACK, loopbackBufferDuration, 0, raw, nil); err != nil {
		return nil, 0, wrapSystemAudio("cannot open loopback", err)
	}

	var capture *wca.IAudioCaptureClient
	if err := client.GetService(wca.IID_IAudioCaptureClient, &capture); err != nil {
		return nil, 0, wrapSystemAudio("no capture client", err)
	}
	defer releaseCOM(capture)
	if err := client.Start(); err != nil {
		return nil, 0, wrapSystemAudio("cannot start loopback", err)
	}
	defer func() { _ = client.Stop() }()

	want := format.rate * seconds
	frameBytes := format.kind.size() * format.channels
	pcm := make([]float32, 0, want+format.rate/10)
	ticker := time.NewTicker(loopbackPoll)
	defer ticker.Stop()
	// 没有任何应用在播放时，回环不会产生包。等够一个片段还没有包，就当作
	// 没听到，而不是拖到整轮超时。
	started := time.Now()
	silentAfter := time.Duration(seconds)*time.Second + loopbackPoll
	for len(pcm) < want {
		select {
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		case <-ticker.C:
		}
		if len(pcm) == 0 && time.Since(started) > silentAfter {
			return nil, 0, errRecognitionSilent
		}
		for {
			var size uint32
			if err := capture.GetNextPacketSize(&size); err != nil {
				return nil, 0, wrapSystemAudio("cannot read loopback", err)
			}
			if size == 0 {
				break
			}
			var data *byte
			var frames, flags uint32
			var devicePos, qpcPos uint64
			if err := capture.GetBuffer(&data, &frames, &flags, &devicePos, &qpcPos); err != nil {
				return nil, 0, wrapSystemAudio("cannot read loopback", err)
			}
			// 空包也要 release；否则这个内层循环会一直问同一个包。
			if frames == 0 {
				_ = capture.ReleaseBuffer(frames)
				break
			}
			if flags&wca.AUDCLNT_BUFFERFLAGS_SILENT != 0 || data == nil {
				// 静音包也计入长度，后面的静音判断才知道确实没声音。
				pcm = append(pcm, make([]float32, int(frames))...)
			} else {
				chunk := unsafe.Slice(data, int(frames)*frameBytes)
				pcm = append(pcm, decodeLoopbackFrames(chunk, format)...)
			}
			if err := capture.ReleaseBuffer(frames); err != nil {
				return nil, 0, wrapSystemAudio("cannot release loopback", err)
			}
			// 一次多读一点，下一轮直接凑够，避免在同一个包循环里打转。
			if len(pcm) >= want {
				break
			}
		}
		if progress != nil {
			progress(min(float32(len(pcm))/float32(want), 1))
		}
	}
	return pcm[:want], format.rate, nil
}

// Close 无事可做：Capture 返回前已经 Stop 并释放了 COM 对象。接口要求
// 幂等 Close，这里保持无状态。
func (c *loopbackCapture) Close() {}

// loopbackMixFormat 把 WAVEFORMATEX 解析成下混要用的格式。EXTENSIBLE 的
// 真实标签在 cbSize 之后的 SubFormat GUID 里。
func loopbackMixFormat(format *wca.WAVEFORMATEX) (mixFormat, error) {
	if format == nil || format.NChannels == 0 || format.NSamplesPerSec == 0 {
		return mixFormat{}, errMixFormat
	}
	var sub uint32
	if format.WFormatTag == waveFormatExtensible {
		if format.CbSize < 22 {
			return mixFormat{}, errMixFormat
		}
		// WAVEFORMATEXTENSIBLE 依次是 WAVEFORMATEX(18)、wValidBitsPerSample(2)、
		// dwChannelMask(4)，SubFormat GUID 的 Data1 在偏移 24。
		sub = *(*uint32)(unsafe.Add(unsafe.Pointer(format), 24))
	}
	kind, err := sampleKindOf(format.WFormatTag, format.WBitsPerSample, sub)
	if err != nil {
		return mixFormat{}, err
	}
	return mixFormat{rate: int(format.NSamplesPerSec), channels: int(format.NChannels), kind: kind}, nil
}

// initLoopbackCOM 在采集线程上初始化 MTA。S_FALSE 表示同一单元已经初始化
// 过，可以继续用。
func initLoopbackCOM() error {
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		var oleErr *ole.OleError
		if errors.As(err, &oleErr) && oleErr.Code() == 1 { // S_FALSE
			return nil
		}
		return err
	}
	return nil
}

// releaseCOM 释放一个 COM 对象；nil 不释放。
func releaseCOM(obj interface{ Release() int32 }) {
	if obj != nil {
		obj.Release()
	}
}

// wrapSystemAudio 把 COM 失败归到“系统输出不可用”，与识曲服务失败区分。
func wrapSystemAudio(what string, err error) error {
	return fmt.Errorf("%w: %s: %v", errRecognitionSystem, what, err)
}
