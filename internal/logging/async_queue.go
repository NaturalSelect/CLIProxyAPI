package logging

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"sync"
)

// jobQueue runs submitted jobs on a fixed set of background workers.
// A full queue blocks Submit, so memory stays bounded and no job is dropped.
type jobQueue struct {
	mu     sync.RWMutex
	closed bool
	jobs   chan func()
	exited sync.WaitGroup
}

func newJobQueue(workers, capacity int) *jobQueue {
	q := &jobQueue{jobs: make(chan func(), capacity)}
	q.exited.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer q.exited.Done()
			for job := range q.jobs {
				job()
			}
		}()
	}
	return q
}

// Submit queues job and reports false once the queue is closed, so the caller can run it inline.
func (q *jobQueue) Submit(job func()) bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if q.closed {
		return false
	}
	q.jobs <- job
	return true
}

// Close waits for every queued job to finish. It is safe to call more than once.
func (q *jobQueue) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	q.closed = true
	close(q.jobs)
	q.exited.Wait()
}

const (
	logWriterQueueSize = 4096
	// NOTE: One worker keeps log lines in the order they were written.
	logWriterWorkers = 1
)

// asyncLogWriter moves the blocking write to out off the goroutine that logs.
// After Close it writes synchronously, so late log lines are never lost.
type asyncLogWriter struct {
	out   io.Writer
	queue *jobQueue
}

func newAsyncLogWriter(out io.Writer) *asyncLogWriter {
	return &asyncLogWriter{out: out, queue: newJobQueue(logWriterWorkers, logWriterQueueSize)}
}

func (w *asyncLogWriter) Write(p []byte) (int, error) {
	// NOTE: logrus reuses the buffer behind p after Write returns.
	line := bytes.Clone(p)
	if !w.queue.Submit(func() { w.writeLine(line) }) {
		return w.out.Write(p)
	}
	return len(p), nil
}

func (w *asyncLogWriter) writeLine(line []byte) {
	if _, errWrite := w.out.Write(line); errWrite != nil {
		fmt.Fprintf(os.Stderr, "Failed to write to log, %v\n", errWrite)
	}
}

func (w *asyncLogWriter) Close() {
	w.queue.Close()
}
