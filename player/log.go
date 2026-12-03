package main

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"time"
)

var (
	secretsMu sync.Mutex
	secrets   []string
)

// addSecret registers a string (and for URLs its host and dir) to scrub from logs.
func addSecret(s string) {
	secretsMu.Lock()
	defer secretsMu.Unlock()
	add := func(x string) {
		if len(x) >= 4 {
			secrets = append(secrets, x)
		}
	}
	add(s)
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		d := *u
		d.Path = path.Dir(u.Path)
		d.RawQuery = ""
		add(d.String())
		add(u.Host)
		add(u.Hostname())
		if u.RawQuery != "" {
			add(u.RawQuery)
		}
	}
}

func scrub(s string) string {
	secretsMu.Lock()
	defer secretsMu.Unlock()
	for _, x := range secrets {
		s = strings.ReplaceAll(s, x, "[redacted]")
	}
	return s
}

type rotWriter struct {
	mu   sync.Mutex
	path string
	f    *os.File
	n    int64
}

func (w *rotWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	os.Stdout.Write(p)
	if w.f == nil {
		f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			return len(p), nil
		}
		st, _ := f.Stat()
		w.f, w.n = f, st.Size()
	}
	if w.n > 1<<20 {
		w.f.Close()
		os.Rename(w.path, w.path+".1")
		f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
		if err != nil {
			w.f = nil
			return len(p), nil
		}
		w.f, w.n = f, 0
	}
	n, _ := w.f.Write(p)
	w.n += int64(n)
	return len(p), nil
}

func setupFileLog() {
	os.MkdirAll(cubeDir, 0755)
	log.SetOutput(&rotWriter{path: cubeDir + "/player.log"})
}

func logf(f string, a ...any) {
	log.Print(scrub(fmt.Sprintf(f, a...)))
}

func clockValid() bool { return time.Now().Year() >= 2025 }
