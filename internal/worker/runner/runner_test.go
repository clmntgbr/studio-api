package runner

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// inFlight tracks how many handlers run at the same time.
type inFlight struct {
	cur, peak atomic.Int32
}

func (f *inFlight) enter() {
	n := f.cur.Add(1)
	for {
		p := f.peak.Load()
		if n <= p || f.peak.CompareAndSwap(p, n) {
			return
		}
	}
}

func (f *inFlight) leave() { f.cur.Add(-1) }

func feed(n int) chan amqp.Delivery {
	ch := make(chan amqp.Delivery, n)
	for i := 0; i < n; i++ {
		ch <- amqp.Delivery{DeliveryTag: uint64(i + 1)}
	}
	return ch
}

func noErr(t *testing.T) func(error) {
	return func(err error) { t.Errorf("unexpected handler error: %v", err) }
}

func TestDispatch_ClosedChannelReturnsError(t *testing.T) {
	for _, concurrency := range []int{1, 4} {
		ch := feed(3)
		close(ch)
		var handled atomic.Int32
		err := dispatch(context.Background(), ch, concurrency, func(context.Context, amqp.Delivery) error {
			handled.Add(1)
			return nil
		}, noErr(t))
		if !errors.Is(err, ErrDeliveriesClosed) {
			t.Fatalf("concurrency=%d: err = %v, want ErrDeliveriesClosed", concurrency, err)
		}
		if got := handled.Load(); got != 3 {
			t.Fatalf("concurrency=%d: handled = %d, want 3 (dispatch must wait for in-flight handlers)", concurrency, got)
		}
	}
}

func TestDispatch_SerialHandlesInOrder(t *testing.T) {
	ch := feed(5)
	close(ch)
	var (
		flight inFlight
		mu     sync.Mutex
		order  []uint64
	)
	_ = dispatch(context.Background(), ch, 1, func(_ context.Context, d amqp.Delivery) error {
		flight.enter()
		defer flight.leave()
		time.Sleep(time.Millisecond)
		mu.Lock()
		order = append(order, d.DeliveryTag)
		mu.Unlock()
		return nil
	}, noErr(t))
	if p := flight.peak.Load(); p != 1 {
		t.Fatalf("peak concurrency = %d, want 1", p)
	}
	for i, tag := range order {
		if tag != uint64(i+1) {
			t.Fatalf("order = %v, want 1..5", order)
		}
	}
}

func TestDispatch_BoundsConcurrency(t *testing.T) {
	const concurrency = 3
	ch := feed(10)
	close(ch)
	var flight inFlight
	release := make(chan struct{})
	started := make(chan struct{}, 10)
	done := make(chan error, 1)
	go func() {
		done <- dispatch(context.Background(), ch, concurrency, func(context.Context, amqp.Delivery) error {
			flight.enter()
			defer flight.leave()
			started <- struct{}{}
			<-release
			return nil
		}, noErr(t))
	}()
	for i := 0; i < concurrency; i++ {
		<-started
	}
	// Give dispatch a chance to (wrongly) start a 4th handler.
	time.Sleep(20 * time.Millisecond)
	if p := flight.peak.Load(); p != concurrency {
		t.Fatalf("peak concurrency = %d, want %d", p, concurrency)
	}
	close(release)
	if err := <-done; !errors.Is(err, ErrDeliveriesClosed) {
		t.Fatalf("err = %v", err)
	}
	if p := flight.peak.Load(); p > concurrency {
		t.Fatalf("peak concurrency = %d, want <= %d", p, concurrency)
	}
}

func TestDispatch_CancelReturnsNilAfterInFlight(t *testing.T) {
	for _, concurrency := range []int{1, 2} {
		ch := make(chan amqp.Delivery, 1)
		ch <- amqp.Delivery{DeliveryTag: 1}
		ctx, cancel := context.WithCancel(context.Background())
		var finished atomic.Bool
		err := dispatch(ctx, ch, concurrency, func(context.Context, amqp.Delivery) error {
			cancel()
			time.Sleep(10 * time.Millisecond)
			finished.Store(true)
			return nil
		}, noErr(t))
		if err != nil {
			t.Fatalf("concurrency=%d: err = %v, want nil on cancel", concurrency, err)
		}
		if !finished.Load() {
			t.Fatalf("concurrency=%d: dispatch returned before the in-flight handler finished", concurrency)
		}
	}
}

func TestDispatch_ReportsHandlerErrors(t *testing.T) {
	ch := feed(2)
	close(ch)
	boom := errors.New("boom")
	var reported atomic.Int32
	_ = dispatch(context.Background(), ch, 2, func(context.Context, amqp.Delivery) error {
		return boom
	}, func(err error) {
		if errors.Is(err, boom) {
			reported.Add(1)
		}
	})
	if got := reported.Load(); got != 2 {
		t.Fatalf("reported = %d, want 2", got)
	}
}
