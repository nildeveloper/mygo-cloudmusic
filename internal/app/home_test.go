package app

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

type homeTestTransport func(*http.Request) (*http.Response, error)

func (f homeTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Clicking an already selected Home requests fresh recommendations without clearing its cards or adding history.
func TestSelectedHomeRefreshes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		requests := make(chan string, 8)
		transport := http.DefaultTransport
		http.DefaultTransport = homeTestTransport(func(r *http.Request) (*http.Response, error) {
			requests <- r.URL.Path
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":200}`))}, nil
		})
		defer func() { http.DefaultTransport = transport }()

		a := newTestApp()
		a.featured = []netease.Playlist{{ID: 42, Name: "旧推荐"}}
		view := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			a.navItem(c, iconHome, "为你推荐", route{page: pageHome})
		}, 240, 100)
		view.Frame()
		for range 2 {
			if err := view.Click("为你推荐"); err != nil {
				t.Fatal(err)
			}
			view.Frame()
		}
		synctest.Wait()
		featured := 0
		close(requests)
		for path := range requests {
			if path == "/api/personalized/playlist" {
				featured++
			}
		}
		if featured != 1 || !a.homeLoading || len(a.history) != 0 || len(a.featured) != 1 || a.featured[0].ID != 42 {
			t.Fatalf("requests = %d, loading = %t, history = %v, cards = %v", featured, a.homeLoading, a.history, a.featured)
		}
	})
}
