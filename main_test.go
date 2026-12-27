package main

import (
    "bytes"
    "fmt"
    "io"
    "net/http"
    "net/http/httptest"
    "os"
    "sync"
    "testing"
    "time"
)

func TestTimeoutBoundsWholeRequest(t *testing.T) {
    started := make(chan struct{})
    srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        close(started)
        time.Sleep(3 * time.Second)
        w.WriteHeader(http.StatusOK)
        _, _ = w.Write([]byte("late"))
    }))
    defer srv.Close()

    client := newClient(1 * time.Second)
    work := make(chan string, 1)
    work <- srv.URL
    close(work)

    var wg sync.WaitGroup
    wg.Add(1)

    out := captureStdout(t, func() {
        start := time.Now()
        doWork(work, client, &wg, 0, 0, false)
        elapsed := time.Since(start)
        if elapsed > 2*time.Second {
            t.Errorf("request was not bounded by timeout; took %s", elapsed)
        }
    })

    select {
    case <-started:
    case <-time.After(2 * time.Second):
        t.Fatal("server never received the request")
    }

    if !bytes.Contains([]byte(out), []byte("999")) {
        t.Fatalf("expected timeout error output, got %q", out)
    }
    if !bytes.Contains([]byte(out), []byte(srv.URL)) {
        t.Fatalf("expected URL in output, got %q", out)
    }
}

func TestDefaultOutputOmitsLength(t *testing.T) {
    body := []byte("hello world")
    srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
        _, _ = w.Write(body)
    }))
    defer srv.Close()

    client := newClient(5 * time.Second)
    work := make(chan string, 1)
    work <- srv.URL
    close(work)

    var wg sync.WaitGroup
    wg.Add(1)
    out := captureStdout(t, func() {
        doWork(work, client, &wg, 0, 0, false)
    })

    want := fmt.Sprintf("200 %s\n", srv.URL)
    if out != want {
        t.Fatalf("default output = %q, want %q", out, want)
    }
}

func TestLengthFlagPrintsBodySize(t *testing.T) {
    body := []byte("hello world")
    srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
        _, _ = w.Write(body)
    }))
    defer srv.Close()

    client := newClient(5 * time.Second)
    work := make(chan string, 1)
    work <- srv.URL
    close(work)

    var wg sync.WaitGroup
    wg.Add(1)
    out := captureStdout(t, func() {
        doWork(work, client, &wg, 0, 0, true)
    })

    want := fmt.Sprintf("200 %d %s\n", len(body), srv.URL)
    if out != want {
        t.Fatalf("length output = %q, want %q", out, want)
    }
}

func captureStdout(t *testing.T, fn func()) string {
    t.Helper()
    r, w, err := os.Pipe()
    if err != nil {
        t.Fatal(err)
    }
    old := os.Stdout
    os.Stdout = w
    fn()
    _ = w.Close()
    os.Stdout = old
    var buf bytes.Buffer
    if _, err := io.Copy(&buf, r); err != nil {
        t.Fatal(err)
    }
    _ = r.Close()
    return buf.String()
}
