package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 资源评论拥有自己的实例，打开或关闭资源不会改写正在播放的歌曲评论。
type resourceCommentsDialog struct {
	comments commentState
	title    string
	route    route
	epoch    uint64
}

func resourceCommenter(lib *library) music.ResourceCommenter {
	if lib == nil {
		return nil
	}
	source, _ := lib.src.(music.ResourceCommenter)
	// 插件桥接统一实现接口，仍须核验实际导出：只要读评论能用就先露出入口，
	// 点赞和发言按各自导出的能力单独隐藏，避免只读音源连带看不到书评。
	if p := pluginOf(lib); p != nil && !p.Can("commentsOf") {
		return nil
	}
	return source
}

// canLikeCommentOf 与 canPostCommentOf 只限制写操作；
// 非插件音源没有导出表，按接口存在处理，沿用原有行为。
func canLikeCommentOf(lib *library) bool {
	if p := pluginOf(lib); p != nil {
		return p.Can("likeCommentOf")
	}
	return true
}

func canPostCommentOf(lib *library) bool {
	if p := pluginOf(lib); p != nil {
		return p.Can("postCommentOf")
	}
	return true
}

func (a *app) resourceCommentsButton(c *ui.Context, kind, id, title string) {
	if id == "" || resourceCommenter(a.library) == nil {
		return
	}
	if pillButton(c.Key("resource-comments"), iconComment, T("Comments"), a.pal.hover.Over(a.pal.bg), a.pal.text).Clicked() {
		a.openResourceComments(kind, id, title)
	}
}

func (a *app) openResourceComments(kind, id, title string) {
	lib := a.library
	if id == "" || resourceCommenter(lib) == nil {
		return
	}
	d := &resourceCommentsDialog{
		comments: commentState{lib: lib, kind: kind, id: id, liking: map[string]bool{}},
		title:    title, route: a.route, epoch: lib.pageEpoch,
	}
	a.resourceComments = d
	a.loadResourceComments(&d.comments)
}

func (a *app) resourceCommentsCurrent(cs *commentState) bool {
	d := a.resourceComments
	// 实例还区分关闭后重开同一资源；来源失效或路由改变时丢弃迟到结果。
	return d != nil && &d.comments == cs && a.route == d.route && a.library == cs.lib && a.libraryCurrent(cs.lib, d.epoch)
}

func (a *app) loadResourceComments(cs *commentState) {
	source := resourceCommenter(cs.lib)
	if source == nil || cs.loading || cs.loaded && !cs.more || !a.resourceCommentsCurrent(cs) {
		return
	}
	kind, id, offset := cs.kind, cs.id, cs.offset
	cs.loading, cs.err = true, ""
	go func() {
		page, err := answered(source.CommentsOf(kind, id, offset))
		a.post(func() {
			if !a.resourceCommentsCurrent(cs) {
				return
			}
			cs.loading = false
			if err != nil {
				cs.err = a.problem(cs.lib, err, T("Couldn't load the comments"), "Comments Of")
				return
			}
			a.sourceResult(cs.lib, "Comments Of", nil)
			seen := make(map[string]bool, len(cs.list))
			for _, cm := range cs.list {
				seen[cm.ID] = true
			}
			for _, cm := range page.Comments {
				if !seen[cm.ID] {
					cs.list = append(cs.list, cm)
					seen[cm.ID] = true
				}
			}
			// 服务端分页位置独立于本地发表和去重，重试仍从同一位置开始。
			cs.offset += len(page.Comments)
			cs.loaded, cs.more = true, page.More && len(page.Comments) > 0
			cs.total = max(page.Total, len(cs.list))
		})
	}()
}

func (a *app) toggleResourceCommentLike(cs *commentState, commentID string) {
	source := resourceCommenter(cs.lib)
	cm := cs.find(commentID)
	if source == nil || cm == nil || cs.liking[commentID] || !canLikeCommentOf(cs.lib) || !a.resourceCommentsCurrent(cs) {
		return
	}
	if cs.lib.signedOut() {
		a.promptSignIn(cs.lib)
		return
	}
	kind, id, like := cs.kind, cs.id, !cm.Liked
	cs.liking[commentID] = true
	cs.setLiked(commentID, like)
	go func() {
		err := source.LikeCommentOf(kind, id, commentID, like)
		a.post(func() {
			if !a.resourceCommentsCurrent(cs) {
				return
			}
			delete(cs.liking, commentID)
			if err != nil {
				cs.setLiked(commentID, !like)
				a.actionFailed(cs.lib, err, T("That didn't work. Try again later."), "Like Comment Of")
				return
			}
			a.sourceResult(cs.lib, "Like Comment Of", nil)
		})
	}()
}

func (a *app) postResourceComment(cs *commentState) {
	source := resourceCommenter(cs.lib)
	text := strings.TrimSpace(cs.draft)
	if source == nil || text == "" || cs.posting || !canPostCommentOf(cs.lib) || !a.resourceCommentsCurrent(cs) {
		return
	}
	if cs.lib.signedOut() {
		a.promptSignIn(cs.lib)
		return
	}
	kind, id, draft := cs.kind, cs.id, cs.draft
	cs.posting = true
	go func() {
		cm, err := source.PostCommentOf(kind, id, text)
		a.post(func() {
			if !a.resourceCommentsCurrent(cs) {
				return
			}
			cs.posting = false
			if err != nil {
				a.actionFailed(cs.lib, err, T("Couldn't post your comment. Try again later."), "Post Comment Of")
				return
			}
			a.sourceResult(cs.lib, "Post Comment Of", nil)
			// 发送过程中继续输入的新草稿应留下，失败也保留原稿供重试。
			if cs.draft == draft {
				cs.draft = ""
			}
			if cm != nil {
				if existing := cs.find(cm.ID); existing != nil {
					*existing = *cm
				} else {
					cs.list = append([]music.Comment{*cm}, cs.list...)
					cs.total++
				}
			}
		})
	}()
}

func (a *app) resourceCommentsView(c *ui.Context) {
	d := a.resourceComments
	open := d != nil && a.resourceCommentsCurrent(&d.comments)
	p := a.pal
	ui.DialogBase(c.Key("resource-comments-dialog"), &open, func(backdrop, panel ui.Element) {
		w, h := c.Size()
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(min(640, w-32)).Height(min(600, h-32)).Padding(20).Gap(12).Radius(14).
			Background(p.bg).TextColor(p.text).Border(1, p.hairline).Label(T("Comments"))
		panel.Children(func() {
			cs := &d.comments
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, T("Comments")).FontSize(19).FontWeight(700)
					ui.Text(c, d.title).FontSize(13).TextColor(p.muted).SingleLine()
				})
				if iconButton(c.Key("close-resource-comments"), iconX, 18, p.muted, T("Close")).Clicked() {
					open = false
				}
			})
			a.commentBox(c, cs)
			ui.Scroll(c.Key("resource-comment-list")).Grow(1).MinHeight(0).TrackScroll(&cs.scroll).Children(func() {
				ui.Column(c).Gap(4).Children(func() {
					now := c.Now()
					for i := range cs.list {
						a.commentRow(c.Key(cs.list[i].ID), cs, &cs.list[i], now)
					}
					ui.Row(c.Key("resource-comment-foot")).Padding(16).Gap(10).Center().Children(func() {
						switch {
						case cs.loading:
							ui.Text(c, T("Loading…")).FontSize(13).TextColor(p.muted)
						case cs.err != "":
							ui.Text(c, cs.err).FontSize(13).TextColor(p.muted).Shrink(1).MinWidth(0)
							if ui.Button(c.Key("retry-resource-comments"), T("Retry")).Clicked() {
								a.loadResourceComments(cs)
							}
						case cs.more:
							if ui.Button(c.Key("more-resource-comments"), T("Load More")).Clicked() {
								a.loadResourceComments(cs)
							}
						case len(cs.list) == 0:
							ui.Text(c, T("No comments yet")).FontSize(14).TextColor(p.muted)
						default:
							ui.Text(c, T("That's all the comments")).FontSize(12).TextColor(p.muted)
						}
					})
				})
			})
		})
	})
	if !open {
		a.resourceComments = nil
	}
}
