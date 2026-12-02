package jsonrpc2

import (
	"context"
	"errors"
	"io"
	"testing"
)

func TestConnFailedWriteCleanup(t *testing.T) {
	tests := []struct {
		name string
		opts []CallOption
	}{
		{name: "default ID"},
		{name: "custom ID", opts: []CallOption{PickID(ID{Num: 42})}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stream := &writeErrorStream{closed: make(chan struct{})}
			c := NewConn(context.Background(), stream, nil)
			defer c.Close()

			pending, err := c.DispatchCall(context.Background(), "pending", nil)
			if err != nil {
				t.Fatal(err)
			}
			stream.writeErr = errors.New("write failed")
			for i := 0; i < 3; i++ {
				if _, err := c.DispatchCall(context.Background(), "failed", nil, test.opts...); !errors.Is(err, stream.writeErr) {
					t.Fatalf("got error %v, want %v", err, stream.writeErr)
				}
				c.mu.Lock()
				count, original := len(c.pending), c.pending[ID{}]
				c.mu.Unlock()
				if count != 1 {
					t.Errorf("after failure %d: got %d pending calls, want 1", i+1, count)
				}
				if original != pending.call {
					t.Errorf("after failure %d: original pending call was removed", i+1)
				}
			}
		})
	}
}

func TestConnDuplicatePendingID(t *testing.T) {
	stream := &writeErrorStream{closed: make(chan struct{})}
	c := NewConn(context.Background(), stream, nil)

	id := PickID(ID{Num: 42})
	first, err := c.DispatchCall(context.Background(), "first", nil, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.DispatchCall(context.Background(), "second", nil, id); err == nil {
		t.Fatal("got nil error for a call reusing a pending ID")
	}

	// The first call must still be tracked, so Close releases its waiter.
	c.Close()
	if err := first.Wait(context.Background(), nil); !errors.Is(err, ErrClosed) {
		t.Fatalf("got error %v from first call, want %v", err, ErrClosed)
	}
}

func TestConnAbandonedCallCleanup(t *testing.T) {
	// The peer never replies, so only Wait giving up can remove the call.
	stream := &writeErrorStream{closed: make(chan struct{})}
	c := NewConn(context.Background(), stream, nil)
	defer c.Close()

	id := PickID(ID{Num: 42})
	w, err := c.DispatchCall(context.Background(), "first", nil, id)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.Wait(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("got error %v, want %v", err, context.Canceled)
	}
	c.mu.Lock()
	count := len(c.pending)
	c.mu.Unlock()
	if count != 0 {
		t.Errorf("got %d pending calls after Wait gave up, want 0", count)
	}
	if _, err := c.DispatchCall(context.Background(), "retry", nil, id); err != nil {
		t.Errorf("retry with the abandoned call's ID: %v", err)
	}
}

type writeErrorStream struct {
	writeErr error
	closed   chan struct{}
}

func (s *writeErrorStream) WriteObject(interface{}) error { return s.writeErr }

func (s *writeErrorStream) ReadObject(interface{}) error {
	<-s.closed
	return io.EOF
}

func (s *writeErrorStream) Close() error {
	close(s.closed)
	return nil
}
