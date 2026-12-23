package player

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"netease-music-mygo/internal/netease"
)

type retryTestTransport func(*http.Request) (*http.Response, error)

func (f retryTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A failed song gets one delayed retry, then advances without looping forever through a broken queue.
func TestPlaybackRetrySkipsAndStops(t *testing.T) {
	var attempts atomic.Int32
	transport := http.DefaultTransport
	http.DefaultTransport = retryTestTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"code":500}`
		if strings.HasSuffix(r.URL.Path, "/player/url/v1") {
			attempts.Add(1)
			body = `{"code":200,"data":[{"code":404}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	defer func() { http.DefaultTransport = transport }()

	synctest.Test(t, func(t *testing.T) {
		posts := make(chan func(), 32)
		p := &Player{at: -1, repeat: RepeatAll, post: func(f func()) { posts <- f }}
		drain := func() {
			for {
				synctest.Wait()
				select {
				case f := <-posts:
					f()
				default:
					return
				}
			}
		}
		p.PlayQueue([]netease.Track{{ID: 1}, {ID: 2}}, 1)
		drain()
		time.Sleep(4999 * time.Millisecond)
		drain()
		if p.Current().ID != 2 || !p.Retrying() || attempts.Load() != 1 {
			t.Fatal("skipped before the five-second wait")
		}
		time.Sleep(time.Millisecond)
		drain()
		if p.Current().ID != 1 || !p.Retrying() || attempts.Load() != 3 {
			t.Fatal("failed retry did not advance to the next track")
		}
		time.Sleep(5 * time.Second)
		drain()
		if p.Current().ID != 1 || p.Playing() || p.Retrying() || p.Err() == "" || attempts.Load() != 4 {
			t.Fatal("a queue of failed tracks should stop with a playback error")
		}
	})
}

// Pausing before an already posted retry runs prevents it from starting a new load.
func TestPauseCancelsPostedPlaybackRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		posts := make(chan func(), 1)
		p := &Player{post: func(f func()) { posts <- f }}
		p.Cue([]netease.Track{{ID: 1}})
		p.playing = true
		p.playbackFailed(errors.New("stream failed"))
		retry := <-posts
		p.TogglePlay()
		retry()
		if p.Playing() || p.Retrying() || p.Loading() {
			t.Fatal("retry started after pausing")
		}
	})
}
