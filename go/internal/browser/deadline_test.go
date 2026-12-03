package browser

import (
	"crypto/sha1" //nolint:gosec // RFC 6455's handshake.
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestHungCommandEndsAtTheStageDeadline: a browser that stops answering (and reading) in the middle
// of a page (books/0003, 0004, 0006, 0007 sat 30+ minutes at 0 CPU, 2026-11-22) fails the page at its
// deadline as an infrastructure failure, without a retry, instead of a silent wait.
func TestHungCommandEndsAtTheStageDeadline(t *testing.T) {
	(&fakeCDP{hangOn: "Runtime.evaluate"}).start(t)
	t.Setenv(stageVariable, "1")
	started := time.Now()
	_, session, err := withPage(t.TempDir(), func(browser *connection) any { return browser.evaluate("1") })
	var unavailable *Unavailable
	if !errors.As(err, &unavailable) || !strings.HasPrefix(unavailable.Reason, "browser stage timed out") || session.Attempts != 1 {
		t.Fatalf("err = %v, session = %+v", err, session)
	}
	if elapsed := time.Since(started); elapsed > 20*time.Second {
		t.Errorf("the hung page took %v", elapsed)
	}
}

// TestWriteToABrowserThatStoppedReadingFails: a frame the browser never reads (a proxy that stalled
// with a whole book's page in flight) fails within its write limit, and the connection with it.
func TestWriteToABrowserThatStoppedReadingFails(t *testing.T) {
	accepted := make(chan net.Conn, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + handshakeGUID)) //nolint:gosec // RFC 6455.
		_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
			"Sec-WebSocket-Accept: "+base64.StdEncoding.EncodeToString(sum[:])+"\r\n\r\n")
		accepted <- conn // held open, never read
	}))
	defer server.Close()
	savedBase, savedRate := writeBase, writeRate
	writeBase, writeRate = 300*time.Millisecond, 1<<30
	defer func() { writeBase, writeRate = savedBase, savedRate }()
	socket, err := dial("ws://"+strings.TrimPrefix(server.URL, "http://")+"/devtools/browser/x", "")
	if err != nil {
		t.Fatal(err)
	}
	defer socket.close()
	conn := <-accepted
	defer func() { _ = conn.Close() }()
	started := time.Now()
	err = socket.send([]byte(strings.Repeat("x", 64<<20)))
	if err == nil || time.Since(started) > 10*time.Second {
		t.Fatalf("a write nobody reads: %v after %v", err, time.Since(started))
	}
	if _, err := socket.receive(); err == nil {
		t.Error("the connection outlived its failed write")
	}
}
