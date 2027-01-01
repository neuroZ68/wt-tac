package live8111

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestPollKeepsLiveStateThroughShortStall(t *testing.T) {
	var stall atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if stall.Load() {
			time.Sleep(httpTimeout + 100*time.Millisecond)
			return
		}
		if r.URL.Path == "/map_info.json" {
			_, _ = w.Write([]byte(`{"valid":true,"map_min":[-65536,-65536],"map_max":[65536,65536]}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	p := NewPoller(srv.URL)
	if st := p.PollOnce(context.Background()); !st.InMatch {
		t.Fatalf("expected a live match, got %+v", st)
	}

	stall.Store(true)
	if st := p.PollOnce(context.Background()); !st.Connected || !st.InMatch {
		t.Fatalf("one late answer dropped the live state: %+v", st)
	}
	stall.Store(false)
	if st := p.PollOnce(context.Background()); !st.InMatch || p.pollTimeouts != 0 {
		t.Fatalf("did not recover after the stall: %+v timeouts=%d", st, p.pollTimeouts)
	}

	stall.Store(true)
	for i := 1; i < maxPollTimeouts; i++ {
		p.PollOnce(context.Background())
	}
	if st := p.PollOnce(context.Background()); st.Connected {
		t.Fatalf("still connected after %d timeouts in a row", maxPollTimeouts)
	}

	stall.Store(false)
	p.PollOnce(context.Background())
	srv.Close()
	if st := p.PollOnce(context.Background()); st.Connected {
		t.Fatal("a closed game should show as offline at once")
	}
}
