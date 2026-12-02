package logging

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func logRequestBody(t *testing.T, logger *FileRequestLogger, requestID, body string) {
	t.Helper()
	errLog := logger.LogRequest(
		"/v1/chat/completions",
		http.MethodPost,
		map[string][]string{"Content-Type": {"application/json"}},
		[]byte(body),
		http.StatusOK,
		map[string][]string{"Content-Type": {"application/json"}},
		[]byte(`{"ok":true}`),
		nil, nil, nil, nil, nil,
		requestID,
		time.Now(),
		time.Now(),
	)
	if errLog != nil {
		t.Fatalf("LogRequest(%s) error: %v", requestID, errLog)
	}
}

func readRequestLogs(t *testing.T, logsDir string) []string {
	t.Helper()
	entries, errRead := os.ReadDir(logsDir)
	if errRead != nil {
		t.Fatalf("failed to read logs dir: %v", errRead)
	}
	var contents []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		raw, errReadLog := os.ReadFile(filepath.Join(logsDir, entry.Name()))
		if errReadLog != nil {
			t.Fatalf("read log file: %v", errReadLog)
		}
		contents = append(contents, string(raw))
	}
	return contents
}

func TestFileRequestLogger_AsyncWritesAreCompleteAfterClose(t *testing.T) {
	logsDir := t.TempDir()
	logger := NewFileRequestLogger(true, logsDir, "", 0)
	logger.EnableAsyncWrites()

	logRequestBody(t, logger, "async-req-1", `{"prompt":"hello-async-1"}`)
	logRequestBody(t, logger, "async-req-2", `{"prompt":"hello-async-2"}`)
	logger.Close()

	contents := readRequestLogs(t, logsDir)
	if len(contents) != 2 {
		t.Fatalf("request log files = %d, want 2", len(contents))
	}
	joined := strings.Join(contents, "\n")
	for _, marker := range []string{"hello-async-1", "hello-async-2"} {
		if !strings.Contains(joined, marker) {
			t.Fatalf("request logs missing %q: %s", marker, joined)
		}
	}
}

func TestFileRequestLogger_WritesSynchronouslyAfterClose(t *testing.T) {
	logsDir := t.TempDir()
	logger := NewFileRequestLogger(true, logsDir, "", 0)
	logger.EnableAsyncWrites()
	logger.Close()

	logRequestBody(t, logger, "late-req", `{"prompt":"hello-late"}`)

	contents := readRequestLogs(t, logsDir)
	if len(contents) != 1 || !strings.Contains(contents[0], "hello-late") {
		t.Fatalf("expected the late request to be written before LogRequest returned, got %v", contents)
	}
}

func TestFileRequestLogger_AsyncCleansBodySourcesAfterWrite(t *testing.T) {
	logsDir := t.TempDir()
	logger := NewFileRequestLogger(true, logsDir, "", 0)
	logger.EnableAsyncWrites()

	timelineSource, errSource := logger.NewFileBodySource("websocket-timeline-async-test")
	if errSource != nil {
		t.Fatalf("logger.NewFileBodySource: %v", errSource)
	}
	if errAppend := timelineSource.AppendPart([]byte("Event: websocket.request\n{}")); errAppend != nil {
		t.Fatalf("AppendPart: %v", errAppend)
	}
	partPaths := timelineSource.Paths()

	errLog := logger.LogRequestWithOptionsAndSources(
		"/v1/responses/ws",
		http.MethodGet,
		map[string][]string{"Upgrade": {"websocket"}},
		nil,
		http.StatusSwitchingProtocols,
		map[string][]string{"Upgrade": {"websocket"}},
		nil, nil,
		timelineSource,
		nil, nil, nil, nil, nil,
		false,
		"async-ws-1",
		time.Now(),
		time.Now(),
	)
	if errLog != nil {
		t.Fatalf("LogRequestWithOptionsAndSources error: %v", errLog)
	}
	logger.Close()

	assertFileBodySourceCleaned(t, partPaths)
	contents := readRequestLogs(t, logsDir)
	if len(contents) != 1 || !strings.Contains(contents[0], "Event: websocket.request") {
		t.Fatalf("expected one log with the websocket timeline, got %v", contents)
	}
}

func TestFileRequestLogger_AsyncSkipsDisabledLogger(t *testing.T) {
	logsDir := t.TempDir()
	logger := NewFileRequestLogger(false, logsDir, "", 0)
	logger.EnableAsyncWrites()

	logRequestBody(t, logger, "disabled-req", `{"prompt":"hello-disabled"}`)
	logger.Close()

	if contents := readRequestLogs(t, logsDir); len(contents) != 0 {
		t.Fatalf("disabled logger wrote %d request logs, want 0", len(contents))
	}
}

func TestFileRequestLogger_AsyncCanBeRestartedAfterClose(t *testing.T) {
	logsDir := t.TempDir()
	logger := NewFileRequestLogger(true, logsDir, "", 0)

	logger.EnableAsyncWrites()
	logger.EnableAsyncWrites()
	logRequestBody(t, logger, "restart-req-1", `{"prompt":"hello-restart-1"}`)
	logger.Close()

	logger.EnableAsyncWrites()
	logRequestBody(t, logger, "restart-req-2", `{"prompt":"hello-restart-2"}`)
	logger.Close()

	joined := strings.Join(readRequestLogs(t, logsDir), "\n")
	for _, marker := range []string{"hello-restart-1", "hello-restart-2"} {
		if !strings.Contains(joined, marker) {
			t.Fatalf("request logs missing %q: %s", marker, joined)
		}
	}
}
