package middleware

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

func newStreamingWrapperWithChunkCapacity(c *gin.Context, capacity int) *ResponseWriterWrapper {
	return &ResponseWriterWrapper{
		ResponseWriter: c.Writer,
		logger:         &testRequestLogger{enabled: true},
		requestInfo: &RequestInfo{
			URL:       "/v1/chat/completions",
			Method:    "POST",
			RequestID: "req-drop",
			Timestamp: time.Now(),
		},
		isStreaming:   true,
		headerWritten: true,
		streamWriter:  &testStreamingLogWriter{},
		chunkChannel:  make(chan []byte, capacity),
		streamDone:    make(chan struct{}),
	}
}

func TestStreamingChunksDroppedByLogWriterAreCounted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	wrapper := newStreamingWrapperWithChunkCapacity(c, 1)

	if _, errWrite := wrapper.Write([]byte("data: one\n\n")); errWrite != nil {
		t.Fatalf("Write error: %v", errWrite)
	}
	if _, errWrite := wrapper.Write([]byte("data: two\n\n")); errWrite != nil {
		t.Fatalf("Write error: %v", errWrite)
	}
	if _, errWrite := wrapper.WriteString("data: three\n\n"); errWrite != nil {
		t.Fatalf("WriteString error: %v", errWrite)
	}

	if wrapper.droppedChunks != 2 {
		t.Fatalf("droppedChunks = %d, want 2", wrapper.droppedChunks)
	}
}

func TestFinalizeWarnsWhenStreamingChunksWereDropped(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	wrapper := newStreamingWrapperWithChunkCapacity(c, 1)
	close(wrapper.streamDone)

	var output bytes.Buffer
	previousOutput := log.StandardLogger().Out
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previousOutput) })

	for i := 0; i < 3; i++ {
		if _, errWrite := wrapper.Write([]byte("data: chunk\n\n")); errWrite != nil {
			t.Fatalf("Write error: %v", errWrite)
		}
	}
	if errFinalize := wrapper.Finalize(c); errFinalize != nil {
		t.Fatalf("Finalize error: %v", errFinalize)
	}

	if !strings.Contains(output.String(), "missing 2 streamed chunks") {
		t.Fatalf("expected a dropped-chunk warning, got log output %q", output.String())
	}
}

func TestFinalizeStaysQuietWhenNoStreamingChunksWereDropped(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	wrapper := newStreamingWrapperWithChunkCapacity(c, 4)
	close(wrapper.streamDone)

	var output bytes.Buffer
	previousOutput := log.StandardLogger().Out
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previousOutput) })

	if _, errWrite := wrapper.Write([]byte("data: chunk\n\n")); errWrite != nil {
		t.Fatalf("Write error: %v", errWrite)
	}
	if errFinalize := wrapper.Finalize(c); errFinalize != nil {
		t.Fatalf("Finalize error: %v", errFinalize)
	}

	if strings.Contains(output.String(), "streamed chunks") {
		t.Fatalf("unexpected dropped-chunk warning: %q", output.String())
	}
}
