package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// A page's input takes text and opens the page it names with the text in it,
// escaped for a query.
func TestBrowseInputOpensPageWithText(t *testing.T) {
	a, ch, asked := browseApp()
	fake(a).browse = func(page string) (*music.Browse, error) {
		asked <- page
		if page == "import" {
			return &music.Browse{Title: "Import", Sections: []music.Section{{
				Input: &music.Input{Label: "Songs", Placeholder: "One a line", Submit: "Import now", Page: "import:input:{value}"},
				Empty: "Nothing yet",
			}}}, nil
		}
		return &music.Browse{Title: "Page " + page}, nil
	}
	a.route = route{page: pageBrowse, src: "fake", id: "import"}
	a.loadBrowse(a.library, "import", false)
	if page := wait(t, asked, "the page"); page != "import" {
		t.Fatalf("asked for %q", page)
	}
	runPost(t, ch)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Songs"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Song One - Artist")
	tt.Frame()
	if err := tt.Click("Import now"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if page := wait(t, asked, "the page the text led to"); page != "import:input:Song+One+-+Artist" {
		t.Fatalf("opened %q", page)
	}
	runPost(t, ch)
	if a.route != (route{page: pageBrowse, src: "fake", id: "import:input:Song+One+-+Artist"}) {
		t.Fatalf("the route is %+v", a.route)
	}
}
