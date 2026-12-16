package main

import (
	"fmt"
	"log"
	"os"
	"runtime/debug"

	"github.com/egoist/mygo"

	"mygo-music/internal/app"
)

func main() {
	// A coding agent starts the app as `<app> mcp`, to use it over MCP.
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		if err := app.ServeMCP(); err != nil {
			log.Fatal(err)
		}
		return
	}

	// 最后一层兜底：界面兜底页没接住的崩溃，至少留下日志并告诉用户去哪找。
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("panic: %v\n%s", recovered, debug.Stack())
			_, _ = mygo.Dialog.Message(mygo.MessageOptions{
				Type:    mygo.MessageError,
				Message: "Oh MyGo Music stopped unexpectedly",
				Detail:  fmt.Sprintf("%v\n\nThe log has the full details.", recovered),
				Buttons: []string{"Close"},
			})
		}
	}()
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
