package logging

import (
	"bytes"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestJobQueueCloseRunsEveryQueuedJob(t *testing.T) {
	queue := newJobQueue(2, 4)

	var ran atomic.Int64
	for i := 0; i < 100; i++ {
		if !queue.Submit(func() { ran.Add(1) }) {
			t.Fatalf("Submit(%d) = false before Close", i)
		}
	}
	queue.Close()

	if got := ran.Load(); got != 100 {
		t.Fatalf("jobs run after Close = %d, want 100", got)
	}
}

func TestJobQueueRejectsSubmitAfterClose(t *testing.T) {
	queue := newJobQueue(1, 1)
	queue.Close()

	if queue.Submit(func() {}) {
		t.Fatal("Submit after Close = true, want false")
	}
	queue.Close()
}

func TestAsyncLogWriterKeepsOrderAndCopiesInput(t *testing.T) {
	sink := &lockedBuffer{}
	writer := newAsyncLogWriter(sink)

	reused := make([]byte, 0, 16)
	for _, line := range []string{"first\n", "second\n", "third\n"} {
		reused = append(reused[:0], line...)
		if n, errWrite := writer.Write(reused); errWrite != nil || n != len(line) {
			t.Fatalf("Write(%q) = %d, %v", line, n, errWrite)
		}
	}
	writer.Close()

	if got, want := sink.String(), "first\nsecond\nthird\n"; got != want {
		t.Fatalf("sink = %q, want %q", got, want)
	}
}

func TestAsyncLogWriterWritesSynchronouslyAfterClose(t *testing.T) {
	sink := &lockedBuffer{}
	writer := newAsyncLogWriter(sink)
	writer.Close()

	if _, errWrite := writer.Write([]byte("late\n")); errWrite != nil {
		t.Fatalf("Write after Close error: %v", errWrite)
	}
	if got := sink.String(); got != "late\n" {
		t.Fatalf("sink right after Write = %q, want %q", got, "late\n")
	}
}

type blockingWriter struct {
	release chan struct{}
	buf     lockedBuffer
}

func (w *blockingWriter) Write(p []byte) (int, error) {
	<-w.release
	return w.buf.Write(p)
}

func TestAsyncLogWriterDoesNotWaitForSlowSink(t *testing.T) {
	sink := &blockingWriter{release: make(chan struct{})}
	writer := newAsyncLogWriter(sink)

	returned := make(chan struct{})
	go func() {
		_, _ = writer.Write([]byte("slow\n"))
		close(returned)
	}()

	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		close(sink.release)
		t.Fatal("Write blocked on a sink that has not accepted the line")
	}

	close(sink.release)
	writer.Close()
	if got := sink.buf.String(); got != "slow\n" {
		t.Fatalf("sink = %q, want %q", got, "slow\n")
	}
}
