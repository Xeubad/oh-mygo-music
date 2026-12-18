package app

import (
	"context"
	"errors"

	"mygo-music/internal/upload"
)

var (
	errUploadInterrupted  = errors.New("upload interrupted")
	errUploadNotSubmitted = errors.New("user confirmed no submission")
)

func uploadStepText(step upload.Step) string {
	switch step {
	case upload.Transferring:
		return T("Sending video…")
	case upload.Editing:
		return T("Filling in post details…")
	case upload.SettingCover:
		return T("Setting cover…")
	case upload.DefaultCover:
		return T("Using default cover")
	case upload.Waiting:
		return T("Waiting for upload to finish…")
	case upload.Submitting:
		return T("Submitting post…")
	case upload.Verifying:
		return T("Checking submission…")
	default:
		return T("Checking account…")
	}
}

// 卡片提示用户下一步能做的事。页面错误和技术细节只进日志。
func uploadProblem(err error, step upload.Step) string {
	switch {
	case errors.Is(err, errUploadInterrupted):
		return T("Interrupted · review before retrying")
	case errors.Is(err, errUploadNotSubmitted):
		return T("Not submitted · ready to retry")
	case errors.Is(err, upload.ErrBilibiliSignInRequired), errors.Is(err, upload.ErrSignInRequired):
		return T("Sign in and retry")
	case errors.Is(err, upload.ErrPendingVideos):
		return T("Resolve pending videos in Creator Center")
	case errors.Is(err, upload.ErrVerification):
		return T("Verify your account in Creator Center")
	case errors.Is(err, upload.ErrRejected):
		return T("Platform rejected the upload")
	case errors.Is(err, upload.ErrWindowClosed):
		return T("Upload window closed")
	case errors.Is(err, errUploadFile):
		return T("Video missing or changed · export again")
	case errors.Is(err, errUploadCheckpoint):
		return T("Cannot save progress · check disk space")
	case errors.Is(err, upload.FormDouyinTitleLimit):
		return Tf("Douyin titles can have up to %d characters", upload.DouyinTitleLimit)
	case errors.Is(err, upload.FormTitle):
		return T("Could not verify the post title")
	case errors.Is(err, upload.FormDescriptionEditor):
		return T("Could not locate the description editor")
	case errors.Is(err, upload.FormDescriptionInput):
		return T("The editor did not accept the description")
	case errors.Is(err, upload.FormDescription):
		return T("Description differs from your draft")
	case errors.Is(err, upload.FormTags):
		return T("Could not verify the tags")
	case errors.Is(err, upload.FormCover):
		return T("Could not verify the cover")
	case errors.Is(err, upload.FormCategory):
		return T("Could not select the Music category")
	case errors.Is(err, upload.FormStatement):
		return T("Could not verify the content declaration")
	case errors.Is(err, upload.ErrForm):
		return T("Post form not ready · try again")
	case errors.Is(err, context.DeadlineExceeded):
		return Tf("Timed out · %s", uploadStepText(step))
	default:
		return Tf("Failed · %s", uploadStepText(step))
	}
}

// 用户已经去过创作者中心后，同一句催办会让人以为处理没生效。
func uploadResultText(r *uploadResult) string {
	if r.handled && errors.Is(r.problem, upload.ErrPendingVideos) {
		return T("Local pending videos · retry when done")
	}
	return uploadProblem(r.problem, r.Step)
}

// 恢复记录只保存原因代码：重启后登录失效仍要给出登录，不能一律说成上次中断。
var uploadProblems = []struct {
	code string
	err  error
}{
	{"sign-in", upload.ErrSignInRequired},
	{"pending-videos", upload.ErrPendingVideos},
	{"verification", upload.ErrVerification},
	{"rejected", upload.ErrRejected},
	{"window-closed", upload.ErrWindowClosed},
	{"file", errUploadFile},
	{"checkpoint", errUploadCheckpoint},
}

func uploadProblemCode(err error) string {
	for _, p := range uploadProblems {
		if errors.Is(err, p.err) {
			return p.code
		}
	}
	return ""
}

func uploadProblemError(code string) error {
	for _, p := range uploadProblems {
		if p.code == code {
			return p.err
		}
	}
	return nil
}
