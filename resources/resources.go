package resources

import _ "embed"

// Icon 与安装包共用同一份原图，避免界面维护另一套近似标识。
//
//go:embed icon.png
var Icon []byte

// Apple Music https://apps.apple.com/cn/app/id1108187390
//
//go:embed apple-music.png
var AppleMusicIcon []byte

// 番茄小说 https://apps.apple.com/cn/app/id1468454200
//
//go:embed fanqie-novel.png
var FanqieNovelIcon []byte

// 网易云音乐
//
//go:embed netease-music.png
var NetEaseMusicIcon []byte

// 汽水音乐
//
//go:embed qishui-music.png
var QishuiMusicIcon []byte

// 哔哩哔哩
//
//go:embed bilibili.png
var BilibiliIcon []byte

//go:embed SourceHanSerifCN-SemiBold.otf
var TitleFont []byte

//go:embed SourceHanSerif-LICENSE.txt
var TitleFontLicense string
