package app

import (
	"context"
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"mygo-music/internal/recognition"
)

// The recorder is a local page in a web view of its own, kept out of sight:
// it reads the microphone with getUserMedia, mixes the channels down and
// hands the samples to Go. The page loads only from the app's own scheme,
// gets the microphone and nothing else, and is destroyed with the round.
// The fingerprint is computed in Go, so no third-party script runs here.

//go:embed recognition_assets
var recognitionAssets embed.FS

// recognitionScheme serves the recorder's page: one scheme, one directory.
const (
	recognitionScheme = "recognition"
	recognitionOrigin = "recognition://localhost"
	// WebView2 maps a custom scheme to http://<scheme>.localhost, which is
	// the origin its permission requests name.
	recognitionWebViewOrigin = "http://recognition.localhost"
	// How long the page gets to load before the round fails.
	recognitionPageTimeout = 10 * time.Second
	// How often the page is asked for the samples it heard.
	recognitionPoll = 150 * time.Millisecond
)

var recognitionSchemeOnce struct {
	sync.Once
	err error
}

// ensureRecognitionScheme registers the page's scheme once, before any window
// that loads it is made.
func ensureRecognitionScheme() error {
	recognitionSchemeOnce.Do(func() {
		dir, err := fs.Sub(recognitionAssets, "recognition_assets")
		if err != nil {
			recognitionSchemeOnce.err = err
			return
		}
		recognitionSchemeOnce.err = mygo.Protocol.Handle(recognitionScheme, mygo.FileServer(dir))
	})
	return recognitionSchemeOnce.err
}

// webViewCapture is one round's web view: made with the round, destroyed with
// it, whether the round answered, failed or was cancelled.
type webViewCapture struct {
	win  *mygo.Window
	once sync.Once
}

// newWebViewCapture makes the round's recorder. It fails where the system has
// no web view to run it in, rather than installing one.
func newWebViewCapture() (audioCapture, error) {
	if err := ensureRecognitionScheme(); err != nil {
		return nil, fmt.Errorf("recognition: %w", err)
	}
	// On Linux the first web view loads WebKitGTK and takes the thread it is
	// asked on; ask on the main thread, as signing in does.
	var available bool
	mygo.RunOnMain(func() { available = mygo.WebViewAvailable() })
	if !available {
		return nil, errRecognitionHost
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:  "Recognition",
		Hidden: true,
		Width:  1,
		Height: 1,
		URL:    recognitionOrigin + "/page.html",
		Page: mygo.PageOptions{
			// 页面不是本应用的可信界面：它不调用 Go，也不去别的来源。
			Untrusted: true,
			Session:   mygo.NewEphemeralSession(),
			// 隐藏窗口没有用户手势；采集与音频处理不能因此停摆。
			Autoplay:             mygo.AutoplayAllow,
			BackgroundThrottling: mygo.ThrottlingOff,
		},
	})
	if win == nil {
		return nil, errors.New("recognition: cannot open the recorder")
	}
	win.Page().SetPermissionHandler(func(req mygo.PermissionRequest) bool {
		// 只放行这一个页面的一种权限，其余全部拒绝。
		if !recognitionPageOrigin(req.Origin) || len(req.Permissions) == 0 {
			return false
		}
		for _, p := range req.Permissions {
			if p != mygo.PermissionMicrophone {
				return false
			}
		}
		return true
	})
	return &webViewCapture{win: win}, nil
}

// recognitionPageOrigin says whether an origin is the recorder's page.
func recognitionPageOrigin(origin string) bool {
	origin = strings.TrimSuffix(strings.ToLower(origin), "/")
	return origin == recognitionOrigin || origin == recognitionWebViewOrigin
}

// Capture reads the microphone until it has seconds of audio, and returns it
// mixed down to mono at the page's rate. Cancelling the context stops the
// page and releases the device before returning.
func (c *webViewCapture) Capture(ctx context.Context, seconds int, progress func(done float32)) ([]float32, int, error) {
	page := c.win.Page()
	if page == nil {
		return nil, 0, errors.New("recognition: the recorder closed")
	}
	if err := c.waitReady(ctx); err != nil {
		return nil, 0, err
	}
	ready, err := page.EvalContext(ctx, "Rec.begin()")
	if err != nil {
		return nil, 0, fmt.Errorf("recognition: %w", err)
	}
	rate, err := recognitionPageRate(ready)
	if err != nil {
		return nil, 0, err
	}
	want := rate * seconds
	pcm := make([]float32, 0, want+4096)
	tick := time.NewTicker(recognitionPoll)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			c.stopPage()
			return nil, 0, ctx.Err()
		case <-tick.C:
			raw, err := page.EvalContext(ctx, "Rec.take()")
			if err != nil {
				c.stopPage()
				return nil, 0, fmt.Errorf("recognition: %w", err)
			}
			if chunk, ok := raw.(string); ok && chunk != "" {
				bytes, err := recognition.DecodeBase64(chunk)
				if err != nil {
					c.stopPage()
					return nil, 0, err
				}
				for i := 0; i+4 <= len(bytes); i += 4 {
					pcm = append(pcm, math.Float32frombits(binary.LittleEndian.Uint32(bytes[i:])))
				}
			}
			if len(pcm) >= want {
				c.stopPage()
				return pcm[:want], rate, nil
			}
			if progress != nil {
				progress(float32(len(pcm)) / float32(want))
			}
		}
	}
}

// recognitionPageRate reads what the page's begin() answered: the sample rate,
// or a DOMException name the page returned instead of throwing. 权限和设备
// 受阻归为设备问题，面板才不会误报成识曲服务失败。
func recognitionPageRate(ready interface{}) (int, error) {
	if s, ok := ready.(string); ok && strings.HasPrefix(s, "error:") {
		return 0, fmt.Errorf("%w: %s", errRecognitionDevice, strings.TrimPrefix(s, "error:"))
	}
	rate, ok := ready.(float64)
	if !ok || rate <= 0 || rate > 192000 {
		return 0, errors.New("recognition: the recorder gave no sample rate")
	}
	return int(rate), nil
}

// waitReady waits for the page's script to load.
func (c *webViewCapture) waitReady(ctx context.Context) error {
	deadline := time.Now().Add(recognitionPageTimeout)
	for {
		v, err := c.win.Page().EvalContext(ctx, "typeof Rec")
		if err == nil && v == "object" {
			return nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return fmt.Errorf("recognition: %w", err)
			}
			return errors.New("recognition: the recorder page did not load")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// stopPage stops the tracks and closes the audio context. It runs on the
// page's thread through Eval, and gives up if the page is already gone.
func (c *webViewCapture) stopPage() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if page := c.win.Page(); page != nil {
		_, _ = page.EvalContext(ctx, "Rec.end()")
	}
}

// Close destroys the web view, releasing whatever the page still held. It is
// safe to call from any goroutine, and more than once.
func (c *webViewCapture) Close() {
	c.once.Do(func() {
		c.stopPage()
		c.win.Close()
	})
}
