package upload

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// 标签是完整话题，同名前缀不能吞掉用户选中的短标签。
func TestDouyinDescriptionTopics(t *testing.T) {
	text := douyinDescriptionText(Post{Description: "Live #MusicVideo", Tags: []string{"Music", "MusicVideo", "Music"}})
	if text != "Live #MusicVideo #Music" {
		t.Fatal(text)
	}
}

// 回归：发布后的跳转有时使脚本报错，不能像轮询按钮那样再点一次。
func TestSubmitOnce(t *testing.T) {
	for _, test := range []struct {
		name                      string
		stop, clickErr, verifyErr error
		clicks                    int
		steps                     []Step
	}{
		{"checkpoint", errors.New("cannot save"), nil, nil, 0, []Step{Submitting}},
		{"navigation", nil, errors.New("navigation"), nil, 1, []Step{Submitting}},
		{"timeout", nil, nil, context.DeadlineExceeded, 1, []Step{Submitting, Verifying}},
		{"confirmed", nil, nil, nil, 1, []Step{Submitting, Verifying}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var steps []Step
			clicks := 0
			err := submitOnce(t.Context(), func(step Step) error {
				steps = append(steps, step)
				return test.stop
			}, func() error { clicks++; return test.clickErr }, func() error { return test.verifyErr })
			want := test.stop
			if want == nil {
				want = test.clickErr
			}
			if want == nil {
				want = test.verifyErr
			}
			if clicks != test.clicks || !slices.Equal(steps, test.steps) || err != want {
				t.Fatalf("clicks=%d, steps=%v, err=%v", clicks, steps, err)
			}
		})
	}
}

// 提交前最后一次检查时取消，也不能把稿件发出去。
func TestSubmitOnceCanceledAtCheckpoint(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := submitOnce(ctx, func(Step) error { cancel(); return nil }, func() error {
		t.Fatal("published after cancel")
		return nil
	}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
