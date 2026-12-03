package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type EvKind int

const (
	KeyHeart EvKind = iota
	KeyMiddle
	KeyPower
	SwipeNext
	SwipePrev
	Tap
)

func (k EvKind) String() string {
	return [...]string{"heart", "middle", "power", "swipe-next", "swipe-prev", "tap"}[k]
}

type InputEvent struct {
	Kind EvKind
	X, Y int
}

type rawEv struct {
	dev  int // 0 keys, 1 touch
	typ  uint16
	code uint16
	val  int32
	t    time.Time
}

const (
	evSyn = 0
	evKey = 1
	evAbs = 3

	synReport   = 0
	synMTReport = 2

	absX        = 0x00
	absY        = 0x01
	absPressure = 0x18
	absMTMajor  = 0x30
	absMTX      = 0x35
	absMTY      = 0x36
	absMTTrack  = 0x39
	btnTouch    = 0x14a
)

type axis struct{ min, max int32 }

func getAbs(f *os.File, code int) (axis, bool) {
	var info [6]int32
	req := uintptr(0x80184540) + uintptr(code)
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), req, uintptr(unsafe.Pointer(&info[0])))
	if e != 0 || info[2] <= info[1] {
		return axis{}, false
	}
	return axis{info[1], info[2]}, true
}

type Input struct {
	cfg    Config
	raw    chan rawEv
	Out    chan InputEvent
	ax, ay axis
	hasAx  bool
}

func devName(ev string) string {
	b, _ := os.ReadFile("/sys/class/input/" + ev + "/device/name")
	return strings.TrimSpace(string(b))
}

func StartInput(cfg Config) *Input {
	in := &Input{cfg: cfg, raw: make(chan rawEv, 256), Out: make(chan InputEvent, 16)}
	paths, _ := filepath.Glob("/dev/input/event*")
	for _, p := range paths {
		name := devName(filepath.Base(p))
		f, err := os.Open(p)
		if err != nil {
			logf("input: open %s: %v", p, err)
			continue
		}
		dev := 0
		if strings.Contains(strings.ToLower(name), "ft5x") || strings.Contains(strings.ToLower(name), "ts") && !strings.Contains(name, "keyboard") {
			dev = 1
			if x, ok := getAbs(f, absMTX); ok {
				in.ax = x
				if y, ok := getAbs(f, absMTY); ok {
					in.ay = y
					in.hasAx = true
				}
			}
			if !in.hasAx {
				if x, ok := getAbs(f, absX); ok {
					if y, ok := getAbs(f, absY); ok {
						in.ax, in.ay, in.hasAx = x, y, true
					}
				}
			}
			logf("input: touch %s %q range x=%v y=%v", p, name, in.ax, in.ay)
		} else {
			logf("input: keys %s %q", p, name)
		}
		go in.reader(f, dev)
	}
	go in.process()
	return in
}

func (in *Input) reader(f *os.File, dev int) {
	buf := make([]byte, 16*32)
	for {
		n, err := f.Read(buf)
		if err != nil {
			logf("input: read: %v", err)
			time.Sleep(time.Second)
			continue
		}
		now := time.Now()
		for o := 0; o+16 <= n; o += 16 {
			in.raw <- rawEv{
				dev:  dev,
				typ:  binary.LittleEndian.Uint16(buf[o+8:]),
				code: binary.LittleEndian.Uint16(buf[o+10:]),
				val:  int32(binary.LittleEndian.Uint32(buf[o+12:])),
				t:    now,
			}
		}
	}
}

func (in *Input) scale(x, y int32) (int, int) {
	fx, fy := float64(x), float64(y)
	if in.hasAx {
		fx = (fx - float64(in.ax.min)) * 800 / float64(in.ax.max-in.ax.min)
		fy = (fy - float64(in.ay.min)) * 600 / float64(in.ay.max-in.ay.min)
	}
	if in.cfg.SwapXY {
		fx, fy = fy*800/600, fx*600/800
	}
	if in.cfg.InvertX {
		fx = 800 - fx
	}
	if in.cfg.InvertY {
		fy = 600 - fy
	}
	return int(fx), int(fy)
}

func (in *Input) emit(e InputEvent) {
	select {
	case in.Out <- e:
	default:
	}
}

func (in *Input) process() {
	var (
		down           bool
		sx, sy, lx, ly int
		t0, tLast      time.Time
		jumped         bool
		curX, curY     int32
		haveX, haveY   bool
		release        bool
		contacts       int
		sawMT          bool
		ups            []time.Time
		suppressUntil  time.Time
		lastSwipe      time.Time
		lastKey        = map[uint16]time.Time{}
	)
	finish := func(now time.Time) {
		if !down {
			return
		}
		down = false
		dur := tLast.Sub(t0)
		dx, dy := lx-sx, ly-sy
		// burst filter
		cut := now.Add(-2 * time.Second)
		k := 0
		for _, u := range ups {
			if u.After(cut) {
				ups[k] = u
				k++
			}
		}
		ups = append(ups[:k], now)
		if len(ups) >= 3 {
			if now.After(suppressUntil) {
				logf("input: touch burst, suppressing 3s")
			}
			suppressUntil = now.Add(3 * time.Second)
		}
		verdict := "ignored"
		switch {
		case now.Before(suppressUntil):
			verdict = "suppressed"
		case abs(dx) >= 120 && float64(abs(dx)) > 1.5*float64(abs(dy)) &&
			dur >= 80*time.Millisecond && dur <= 800*time.Millisecond && !jumped:
			if now.Sub(lastSwipe) < 3*time.Second {
				verdict = "swipe-ratelimited"
				break
			}
			lastSwipe = now
			if dx < 0 {
				in.emit(InputEvent{Kind: SwipeNext})
				verdict = "swipe-next"
			} else {
				in.emit(InputEvent{Kind: SwipePrev})
				verdict = "swipe-prev"
			}
		case abs(dx) < 30 && abs(dy) < 30 && dur < 500*time.Millisecond && !jumped:
			in.emit(InputEvent{Kind: Tap, X: sx, Y: sy})
			verdict = "tap"
		}
		logf("touch: (%d,%d)->(%d,%d) %dms jump=%v %s", sx, sy, lx, ly, dur.Milliseconds(), jumped, verdict)
	}
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case now := <-tick.C:
			if down && now.Sub(tLast) > 200*time.Millisecond {
				finish(now)
			}
		case e := <-in.raw:
			if e.dev == 0 {
				if e.typ != evKey || e.val != 1 {
					continue
				}
				if e.t.Sub(lastKey[e.code]) < 300*time.Millisecond {
					continue
				}
				lastKey[e.code] = e.t
				switch e.code {
				case in.cfg.KeyHeart:
					in.emit(InputEvent{Kind: KeyHeart})
				case in.cfg.KeyMiddle:
					in.emit(InputEvent{Kind: KeyMiddle})
				case in.cfg.KeyPower:
					in.emit(InputEvent{Kind: KeyPower})
				default:
					logf("input: unmapped key code %d (set key_heart/key_middle/key_power in config)", e.code)
				}
				continue
			}
			switch e.typ {
			case evAbs:
				switch e.code {
				case absMTX, absX:
					if e.code == absMTX {
						sawMT = true
					} else if sawMT {
						continue
					}
					curX, haveX = e.val, true
				case absMTY, absY:
					if e.code == absMTY {
						sawMT = true
					} else if sawMT {
						continue
					}
					curY, haveY = e.val, true
				case absMTTrack:
					if e.val < 0 {
						release = true
					}
				case absMTMajor, absPressure:
					if e.val == 0 {
						release = true
					}
				}
			case evKey:
				if e.code == btnTouch && e.val == 0 {
					release = true
				}
			case evSyn:
				if e.code == synMTReport {
					if haveX || haveY {
						contacts++
					}
					continue
				}
				if e.code != synReport {
					continue
				}
				frameHadPos := haveX && haveY
				if sawMT && contacts == 0 && !frameHadPos {
					release = true
				}
				if release {
					finish(e.t)
				} else if frameHadPos {
					x, y := in.scale(curX, curY)
					if !down {
						down = true
						sx, sy, lx, ly = x, y, x, y
						t0, tLast = e.t, e.t
						jumped = false
					} else {
						if abs(x-lx) > 200 || abs(y-ly) > 200 {
							jumped = true
						}
						lx, ly, tLast = x, y, e.t
					}
				}
				release, haveX, haveY, contacts = false, false, false, 0
			}
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
