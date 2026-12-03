package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const feedDir = cubeDir + "/feed"

type AudioItem struct {
	File    string  `json:"file"`
	Title   string  `json:"title"`
	Seconds float64 `json:"seconds"`
	Sha256  string  `json:"sha256"`
}

type PlayerUpd struct {
	URL    string `json:"url"`
	File   string `json:"file"`
	Sha256 string `json:"sha256"`
}

type Manifest struct {
	Theme               string      `json:"theme"`
	Generated           string      `json:"generated"`
	SlideSeconds        int         `json:"slide_seconds"`
	RefreshAfterSeconds int         `json:"refresh_after_seconds"`
	Slides              []string    `json:"slides"`
	Audio               []AudioItem `json:"audio"`
	Player              *PlayerUpd  `json:"player,omitempty"`
}

func loadManifest() (*Manifest, error) {
	b, err := os.ReadFile(feedDir + "/manifest.json")
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func validName(n string) bool {
	if n == "" || strings.Contains(n, "..") || strings.HasPrefix(n, "/") || strings.Contains(n, "\\") {
		return false
	}
	if strings.HasPrefix(n, "audio/") {
		return !strings.Contains(n[6:], "/") && len(n) > 6
	}
	return !strings.Contains(n, "/")
}

func freeBytes(p string) int64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(p, &st); err != nil {
		return -1
	}
	return int64(st.Bavail) * int64(st.Bsize)
}

func sha256File(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))
}

type Syncer struct {
	base    *url.URL
	client  *http.Client
	notify  chan struct{}
	updated chan struct{} // player update installed
}

func (s *Syncer) resolve(name string) string {
	u, _ := s.base.Parse(name)
	return u.String()
}

// fetch downloads name to dst atomically. If wantSha != "", verifies.
func (s *Syncer) fetch(name, dst, wantSha string, isJPEG bool) error {
	resp, err := s.client.Get(s.resolve(name))
	if err != nil {
		return errors.New(redactErr(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("http %d", resp.StatusCode)
	}
	os.MkdirAll(filepath.Dir(dst), 0755)
	tmp := dst + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, 64<<20))
	f.Sync()
	f.Close()
	if err != nil {
		os.Remove(tmp)
		return errors.New(redactErr(err))
	}
	if wantSha != "" && !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), wantSha) {
		os.Remove(tmp)
		return errors.New("sha256 mismatch")
	}
	if isJPEG {
		jf, err := os.Open(tmp)
		if err != nil {
			return err
		}
		_, _, err = image.DecodeConfig(jf)
		jf.Close()
		if err != nil {
			os.Remove(tmp)
			return fmt.Errorf("bad image: %v", err)
		}
	}
	return os.Rename(tmp, dst)
}

func (s *Syncer) fetchBytes(name string) ([]byte, error) {
	resp, err := s.client.Get(s.resolve(name))
	if err != nil {
		return nil, errors.New(redactErr(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

// syncOnce returns the refresh interval to wait before next run.
func (s *Syncer) syncOnce() (time.Duration, error) {
	raw, err := s.fetchBytes(s.base.String())
	if err != nil {
		return 0, fmt.Errorf("manifest: %v", err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return 0, fmt.Errorf("manifest parse: %v", err)
	}
	if len(m.Slides) == 0 {
		return 0, errors.New("manifest has no slides")
	}
	old, _ := loadManifest()
	genChanged := old == nil || old.Generated != m.Generated
	os.MkdirAll(feedDir+"/audio", 0755)

	got, failed := 0, 0
	keep := map[string]bool{"manifest.json": true}
	for _, n := range m.Slides {
		if !validName(n) {
			logf("sync: skip bad name")
			continue
		}
		keep[n] = true
		dst := feedDir + "/" + n
		_, statErr := os.Stat(dst)
		exists := statErr == nil
		if exists && (strings.HasPrefix(n, "p-") || !genChanged) {
			continue
		}
		if freeBytes(cubeDir) < 20<<20 {
			logf("sync: low space, stopping downloads")
			break
		}
		if err := s.fetch(n, dst, "", true); err != nil {
			logf("sync: %s: %v", n, err)
			failed++
			continue
		}
		got++
	}
	// audio
	verified := map[string]string{}
	if b, err := os.ReadFile(feedDir + "/audio.verified"); err == nil {
		json.Unmarshal(b, &verified)
	}
	for _, a := range m.Audio {
		if !validName(a.File) || !strings.HasPrefix(a.File, "audio/") {
			continue
		}
		keep[a.File] = true
		dst := feedDir + "/" + a.File
		if _, err := os.Stat(dst); err == nil {
			if a.Sha256 == "" || strings.EqualFold(verified[a.File], a.Sha256) {
				continue
			}
			if h := sha256File(dst); strings.EqualFold(h, a.Sha256) {
				verified[a.File] = h
				continue
			}
		}
		if freeBytes(cubeDir) < 20<<20 {
			logf("sync: low space, skipping audio")
			break
		}
		if err := s.fetch(a.File, dst, a.Sha256, false); err != nil {
			logf("sync: %s: %v", a.File, err)
			failed++
			continue
		}
		verified[a.File] = a.Sha256
		got++
	}
	if vb, err := json.Marshal(verified); err == nil {
		os.WriteFile(feedDir+"/audio.verified.tmp", vb, 0644)
		os.Rename(feedDir+"/audio.verified.tmp", feedDir+"/audio.verified")
	}
	// delete unlisted
	removed := 0
	for _, pat := range []string{feedDir + "/*.jpg", feedDir + "/audio/*.ogg", feedDir + "/*.tmp", feedDir + "/audio/*.tmp"} {
		matches, _ := filepath.Glob(pat)
		for _, p := range matches {
			rel := strings.TrimPrefix(p, feedDir+"/")
			if !keep[rel] {
				os.Remove(p)
				removed++
			}
		}
	}
	// write manifest last
	os.WriteFile(feedDir+"/manifest.json.tmp", raw, 0644)
	os.Rename(feedDir+"/manifest.json.tmp", feedDir+"/manifest.json")
	logf("sync: ok theme=%s gen=%s slides=%d audio=%d fetched=%d failed=%d removed=%d",
		m.Theme, m.Generated, len(m.Slides), len(m.Audio), got, failed, removed)
	select {
	case s.notify <- struct{}{}:
	default:
	}
	// player self-update
	if m.Player != nil && m.Player.File == "" && m.Player.URL != "" {
		m.Player.File = m.Player.URL
	}
	if m.Player != nil && m.Player.File != "" && m.Player.Sha256 != "" && (validName(m.Player.File) || strings.HasPrefix(m.Player.File, "https://")) {
		cur := sha256File(cubeDir + "/player")
		if !strings.EqualFold(cur, m.Player.Sha256) && !strings.EqualFold(sha256File("/proc/self/exe"), m.Player.Sha256) {
			nw := cubeDir + "/player.new"
			if err := s.fetch(m.Player.File, nw, m.Player.Sha256, false); err != nil {
				logf("update: %v", err)
			} else {
				os.Chmod(nw, 0755)
				if err := os.Rename(nw, cubeDir+"/player"); err == nil {
					logf("update: installed new player, restarting")
					close(s.updated)
					return 0, nil
				}
			}
		}
	}
	ref := time.Duration(m.RefreshAfterSeconds) * time.Second
	if ref < 5*time.Minute {
		ref = 6 * time.Hour
	}
	return ref, nil
}

func (s *Syncer) loop() {
	backoff := time.Minute
	for {
		if !haveNet() {
			waitNet(5 * time.Minute)
		}
		if !clockValid() {
			if !syncClock() {
				logf("sync: clock not set yet, retry")
				time.Sleep(backoff)
				backoff = min(backoff*2, 30*time.Minute)
				continue
			}
		}
		ref, err := s.syncOnce()
		select {
		case <-s.updated:
			return
		default:
		}
		if err != nil {
			logf("sync: %v (retry in %v)", err, backoff)
			time.Sleep(backoff)
			backoff = min(backoff*2, 30*time.Minute)
			continue
		}
		backoff = time.Minute
		time.Sleep(ref)
	}
}

func startSync(cfg Config) *Syncer {
	s := &Syncer{notify: make(chan struct{}, 1), updated: make(chan struct{})}
	if cfg.FeedURL == "" {
		logf("sync: no feed_url configured, clock only")
		go clockLoop()
		return s
	}
	u, err := url.Parse(cfg.FeedURL)
	if err != nil || !(u.Scheme == "https" || (u.Scheme == "http" && cfg.AllowHTTP)) {
		logf("sync: feed_url invalid, clock only")
		go clockLoop()
		return s
	}
	s.base = u
	s.client = newHTTPClient()
	go s.loop()
	return s
}

// clockLoop sets the clock via SNTP when no feed is configured, so quiet
// hours still work. Re-syncs daily to limit drift.
func clockLoop() {
	backoff := 30 * time.Second
	for {
		if !haveNet() {
			waitNet(5 * time.Minute)
			continue
		}
		if syncClock() {
			backoff = 30 * time.Second
			time.Sleep(24 * time.Hour)
			continue
		}
		time.Sleep(backoff)
		backoff = min(backoff*2, 30*time.Minute)
	}
}
