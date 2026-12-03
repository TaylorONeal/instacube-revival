package main

import (
	"bytes"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// localNow returns local time from a fixed UTC offset plus a DST rule, so the
// player needs no tzdata (the cube's Android 4.0 build has none Go can use).
func localNow(cfg Config) time.Time {
	u := time.Now().UTC()
	off := time.Duration(cfg.TZOffsetMinutes) * time.Minute
	if inDST(u, cfg.DST, cfg.TZOffsetMinutes) {
		off += time.Hour
	}
	return u.Add(off)
}

// inDST implements the two common rules:
//
//	us: second Sunday of March 02:00 local to first Sunday of November 02:00 local
//	eu: last Sunday of March 01:00 UTC to last Sunday of October 01:00 UTC
func inDST(u time.Time, rule string, offMin int) bool {
	y := u.Year()
	nthSunday := func(month time.Month, n int) time.Time {
		t := time.Date(y, month, 1, 0, 0, 0, 0, time.UTC)
		for t.Weekday() != time.Sunday {
			t = t.AddDate(0, 0, 1)
		}
		return t.AddDate(0, 0, 7*(n-1))
	}
	lastSunday := func(month time.Month) time.Time {
		t := time.Date(y, month+1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
		for t.Weekday() != time.Sunday {
			t = t.AddDate(0, 0, -1)
		}
		return t
	}
	switch rule {
	case "us":
		std := time.Duration(offMin) * time.Minute
		start := nthSunday(time.March, 2).Add(2*time.Hour - std)
		end := nthSunday(time.November, 1).Add(2*time.Hour - std - time.Hour)
		return !u.Before(start) && u.Before(end)
	case "eu":
		start := lastSunday(time.March).Add(time.Hour)
		end := lastSunday(time.October).Add(time.Hour)
		return !u.Before(start) && u.Before(end)
	}
	return false
}

func quietHours(cfg Config) bool {
	if !clockValid() || cfg.QuietStart == cfg.QuietEnd {
		return false
	}
	h := localNow(cfg).Hour()
	if cfg.QuietStart > cfg.QuietEnd { // wraps midnight, e.g. 22..8
		return h >= cfg.QuietStart || h < cfg.QuietEnd
	}
	return h >= cfg.QuietStart && h < cfg.QuietEnd
}

type Audio struct {
	mu        sync.Mutex
	muted     bool
	cmd       *exec.Cmd
	wake      chan struct{}
	wasQuiet  bool
	autoplay  bool
	autoMuted bool
	clockSeen bool
	cfg       Config
}

// NewAudio starts muted; CheckQuiet unmutes once the clock is valid and it
// is outside quiet hours (if autoplay).
func NewAudio(cfg Config) *Audio {
	a := &Audio{muted: true, autoMuted: true, autoplay: cfg.Autoplay, cfg: cfg, wake: make(chan struct{}, 1)}
	go a.loop()
	return a
}

func (a *Audio) Muted() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.muted
}

func (a *Audio) killLocked() {
	if a.cmd != nil && a.cmd.Process != nil {
		syscall.Kill(-a.cmd.Process.Pid, syscall.SIGKILL)
	}
}

func (a *Audio) SetMuted(m bool) {
	a.mu.Lock()
	a.muted = m
	if m {
		a.killLocked()
	}
	a.mu.Unlock()
	logf("audio: muted=%v", m)
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func (a *Audio) Toggle() bool {
	m := !a.Muted()
	a.mu.Lock()
	a.autoMuted = false
	a.mu.Unlock()
	a.SetMuted(m)
	return m
}

func (a *Audio) Stop() {
	a.mu.Lock()
	a.muted = true
	a.killLocked()
	a.mu.Unlock()
}

// CheckQuiet mutes on entering quiet hours (configurable, default 22-08 local) and, if the mute
// was automatic and autoplay is on, unmutes on leaving them. Returns true if
// the mute state changed.
func (a *Audio) CheckQuiet() bool {
	if !clockValid() {
		return false
	}
	q := quietHours(a.cfg)
	first := !a.clockSeen
	a.clockSeen = true
	changed := false
	muted := a.Muted()
	if q && (first || !a.wasQuiet) && !muted {
		logf("audio: quiet hours, muting")
		a.SetMuted(true)
		a.mu.Lock()
		a.autoMuted = true
		a.mu.Unlock()
		changed = true
	}
	a.mu.Lock()
	auto := a.autoMuted
	a.mu.Unlock()
	if !q && (first || a.wasQuiet) && muted && auto && a.autoplay {
		logf("audio: outside quiet hours, unmuting")
		a.SetMuted(false)
		changed = true
	}
	a.wasQuiet = q
	return changed
}

func (a *Audio) loop() {
	idx := 0
	for {
		if a.Muted() {
			<-a.wake
			continue
		}
		m, err := loadManifest()
		var tracks []AudioItem
		if err == nil {
			for _, t := range m.Audio {
				if validName(t.File) {
					if _, err := os.Stat(feedDir + "/" + t.File); err == nil {
						tracks = append(tracks, t)
					}
				}
			}
		}
		if len(tracks) == 0 {
			select {
			case <-a.wake:
			case <-time.After(60 * time.Second):
			}
			continue
		}
		idx %= len(tracks)
		t := tracks[idx]
		idx++
		a.mu.Lock()
		if a.muted {
			a.mu.Unlock()
			continue
		}
		cmd := exec.Command("/system/bin/stagefright", "-a", "-o", feedDir+"/"+t.File)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		var errb bytes.Buffer
		cmd.Stderr = &errb
		cmd.Stdout = &errb
		if err := cmd.Start(); err != nil {
			a.mu.Unlock()
			logf("audio: start: %v", err)
			time.Sleep(30 * time.Second)
			continue
		}
		a.cmd = cmd
		a.mu.Unlock()
		logf("audio: playing %s", t.Title)
		t0 := time.Now()
		done := make(chan struct{})
		go func() { cmd.Wait(); close(done) }()
		maxd := time.Duration(t.Seconds*float64(time.Second)) + 10*time.Second
		if t.Seconds <= 0 {
			maxd = 10 * time.Minute
		}
		select {
		case <-done:
		case <-time.After(maxd):
			syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
		}
		a.mu.Lock()
		a.cmd = nil
		a.mu.Unlock()
		if time.Since(t0) < 2*time.Second && !a.Muted() {
			out := errb.Bytes()
			if len(out) > 300 {
				out = out[len(out)-300:]
			}
			code := -1
			if cmd.ProcessState != nil {
				code = cmd.ProcessState.ExitCode()
			}
			logf("audio: track exited fast (code %d): %q, backing off", code, out)
			select {
			case <-a.wake:
			case <-time.After(15 * time.Second):
			}
		}
	}
}
