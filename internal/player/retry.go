package player

import (
	"context"
	"errors"
	"net/http"
	"time"

	"netease-music-mygo/internal/netease"
)

const playbackRetryDelay = 5 * time.Second

func (p *Player) cancelRetry() {
	if p.retryTimer != nil {
		p.retryTimer.Stop()
		p.retryTimer = nil
	}
}

func (p *Player) playbackFailed(err error) {
	p.err, p.errDetails = err.Error(), ""
	if errors.Is(err, context.DeadlineExceeded) {
		p.err = "播放加载超时，请检查网络"
	}
	var failure *netease.StreamError
	blocked := false
	if errors.As(err, &failure) {
		p.errDetails = failure.Diagnostic()
		// A new track cannot fix an expired session or a service cooldown.
		blocked = failure.Code == 301 || failure.ItemCode == 301 || failure.Code == -460 ||
			failure.RetryAfter > 0 || failure.HTTPStatus == http.StatusTooManyRequests || failure.Code == http.StatusTooManyRequests
	}
	if p.Control == nil && p.playing && !blocked {
		if !p.retried {
			gen := p.gen
			p.retryTimer = time.AfterFunc(playbackRetryDelay, func() {
				p.post(func() {
					if p.gen == gen && p.Retrying() && p.Control == nil && p.playing {
						p.retried = true
						// A fresh stream may not have downloaded the old position yet.
						p.loadAttempt(p.at, true, 0)
					}
				})
			})
			p.sync()
			return
		}
		p.failed++
		at := p.at + 1
		if at == len(p.order) && p.repeat == RepeatAll {
			at = 0
		}
		// A broken queue must stop after one pass, even when it loops.
		if p.failed < len(p.order) && at < len(p.order) {
			p.retried = false
			p.loadAttempt(at, true, 0)
			return
		}
	}
	p.playing = false
	p.sync()
}
