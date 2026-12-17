package listening

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// 对端悄悄丢掉连接时（电脑休眠、切网之后很常见），第一次请求会失败，第二次要接着做完。
func TestRequestRetriesDroppedConnection(t *testing.T) {
	served := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served++
		if served == 1 {
			if hijacker, ok := w.(http.Hijacker); ok {
				conn, _, _ := hijacker.Hijack()
				conn.Close()
			}
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	folder := &Folder{
		client:   http.Client{Timeout: 10 * time.Second},
		base:     server.URL + "/",
		relative: "myMusic/fanqie/v1/guest/",
		username: "alice",
		password: "secret",
	}
	id := "0123456789abcdef0123456789abcdef"
	file := File{Device: id, Books: map[string]Mark{
		"7143038691944959011": {
			Chapter:  "7281195245084691518",
			Position: 1000,
			Duration: 2000,
			Tone:     "4",
			Updated:  time.Now().UnixMilli(),
			Device:   id,
			Clock:    map[string]int64{id: 1},
		},
	}}
	if err := folder.Write(context.Background(), id, file); err != nil {
		t.Fatalf("第二次请求应当成功，得到 %v", err)
	}
	if served != 2 {
		t.Fatalf("服务器应当收到两次请求，实际 %d 次", served)
	}
}
