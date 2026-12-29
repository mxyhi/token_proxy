package relay

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestPacketPanicWaitsOnlyForOtherWriters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		var count [2]atomic.Int64
		r := &Relay{
			ctx: ctx, cancel: cancel, start: time.Now(),
			carried: map[string]*[2]atomic.Int64{"udp 127.0.0.1:9": &count},
		}
		ended := make(chan Stats, 1)
		r.o.Ended = func(s Stats) { ended <- s }
		r.packet(func() {
			<-ctx.Done()
			time.Sleep(time.Second)
			count[0].Add(3)
		})
		r.packet(func() { panic("on purpose") })
		// Wait for the report, not end's sync.Once lock, which would
		// prevent the writer's virtual clock from advancing.
		got := <-ended
		r.Close()
		if got.Why != "it broke" || got.Out != 3 {
			t.Errorf("ended: %+v", got)
		}
	})
}

// What a relay's goroutine panics on ends that relay, and not magpie.
func TestARelayThatPanicsEndsAlone(t *testing.T) {
	quick(t, time.Minute)
	ended := make(chan Stats, 1)
	var broken atomic.Bool
	o := options()
	o.Live = func() bool {
		if broken.Load() {
			panic("on purpose")
		}
		return true
	}
	o.Ended = func(s Stats) { ended <- s }
	sdp, r := open(t, line("udp", udpFar(t), 9, ""), o)
	dial(t, doorsOf(t, sdp)[0]).hears(t, "hello")
	broken.Store(true)
	select {
	case s := <-ended:
		if s.Why != "it broke" {
			t.Errorf("ended: %+v", s)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("never ended")
	}
	r.Close()
}
