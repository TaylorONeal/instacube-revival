package main

import (
	"image"
	"os"
	"os/signal"
	"syscall"
	"time"
)

type thumbCache struct {
	m     map[string]image.Image
	order []string
}

func (c *thumbCache) get(path string) image.Image {
	if img, ok := c.m[path]; ok {
		return img
	}
	img, err := loadImage(path)
	if err != nil {
		return nil
	}
	c.m[path] = img
	c.order = append(c.order, path)
	if len(c.order) > 18 {
		delete(c.m, c.order[0])
		c.order = c.order[1:]
	}
	return img
}

func currentSlides() ([]string, int) {
	sec := 20
	m, err := loadManifest()
	if err != nil {
		return nil, sec
	}
	if m.SlideSeconds >= 3 {
		sec = m.SlideSeconds
	}
	var out []string
	for _, s := range m.Slides {
		if !validName(s) {
			continue
		}
		p := feedDir + "/" + s
		if _, err := os.Stat(p); err == nil {
			out = append(out, p)
		}
	}
	return out, sec
}

const (
	galX0, galY0 = 130, 30
	galCell      = 172
	galGap       = 12
)

func runPlayer() {
	setupFileLog()
	cfg := loadConfig()
	logf("player %s starting", version)
	setupNet()
	sy := startSync(cfg)

	fb, err := OpenFB("/dev/graphics/fb0")
	if err != nil {
		fb, err = OpenFB("/dev/fb0")
	}
	if err != nil {
		logf("fb: %v", err)
		os.Exit(1)
	}
	logf("fb: %s", fb.Info())
	fb.Backlight(true)

	au := NewAudio(cfg)
	au.CheckQuiet()
	if !clockValid() && cfg.Autoplay {
		// No clock yet: play now; CheckQuiet mutes later if it turns out to be quiet hours.
		au.SetMuted(false)
	}
	in := StartInput(cfg)

	slides, slideSec := currentSlides()
	logf("slides: %d", len(slides))
	idx := 0
	if clockValid() && len(slides) > 0 {
		idx = int(time.Now().Unix()/int64(slideSec)) % len(slides)
	}

	var base, shown *Frame
	screenOn := true
	gallery := false
	galPage := 0
	tc := &thumbCache{m: map[string]image.Image{}}
	var badgeUntil time.Time

	withBadge := func(fr *Frame) *Frame {
		if time.Now().After(badgeUntil) {
			return fr
		}
		out := fr.Clone()
		fb.FillRect(out, 610, 40, 50, 50, 20, 20, 20)
		if au.Muted() {
			for i := 0; i < 36; i++ {
				fb.FillRect(out, 617+i, 47+i, 3, 3, 230, 40, 40)
				fb.FillRect(out, 650-i, 47+i, 3, 3, 230, 40, 40)
			}
		} else {
			fb.FillRect(out, 620, 57, 10, 16, 240, 240, 240)
			for i := 0; i < 14; i++ {
				fb.FillRect(out, 630+i, 57-i, 2, 16+2*i, 240, 240, 240)
			}
		}
		return out
	}
	present := func(fr *Frame, fade bool) {
		if fr == nil {
			return
		}
		f := withBadge(fr)
		if fade && shown != nil {
			fb.Crossfade(shown, f, time.Second)
		} else {
			fb.Show(f)
		}
		shown = f
	}
	showSlide := func(fade bool) {
		if len(slides) == 0 {
			if img, err := loadImage("/system/cube/fallback.jpg"); err == nil {
				base = fb.FromImage(img)
			} else {
				base = fb.Fill(10, 10, 16)
			}
			present(base, fade)
			return
		}
		for tries := 0; tries < len(slides); tries++ {
			idx = ((idx % len(slides)) + len(slides)) % len(slides)
			img, err := loadImage(slides[idx])
			if err == nil {
				base = fb.FromImage(img)
				present(base, fade)
				return
			}
			logf("slide decode failed, skipping")
			idx++
		}
	}
	drawGallery := func() {
		fr := fb.Fill(8, 8, 12)
		start := galPage * 9
		for i := 0; i < 9 && start+i < len(slides); i++ {
			x := galX0 + (i%3)*(galCell+galGap)
			y := galY0 + (i/3)*(galCell+galGap)
			if img := tc.get(slides[start+i]); img != nil {
				fb.DrawImage(fr, img, x, y, galCell, galCell, true)
			}
			if start+i == idx {
				fb.FillRect(fr, x, y+galCell-4, galCell, 4, 255, 255, 255)
			}
		}
		fb.Show(fr)
		shown = fr
	}

	showSlide(false)

	slideT := time.NewTimer(time.Duration(slideSec) * time.Second)
	resetSlide := func() {
		if !slideT.Stop() {
			select {
			case <-slideT.C:
			default:
			}
		}
		slideT.Reset(time.Duration(slideSec) * time.Second)
	}
	quietT := time.NewTicker(30 * time.Second)
	badgeT := time.NewTimer(time.Hour)
	var galTimeout <-chan time.Time
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)

	flashBadge := func() {
		badgeUntil = time.Now().Add(2 * time.Second)
		badgeT.Reset(2100 * time.Millisecond)
		if !gallery && base != nil {
			present(base, false)
		}
	}
	exitGallery := func() {
		gallery = false
		galTimeout = nil
		showSlide(false)
		resetSlide()
	}

	for {
		select {
		case <-sig:
			logf("signal, exiting")
			au.Stop()
			os.Exit(0)
		case <-sy.updated:
			au.Stop()
			os.Exit(0)
		case <-sy.notify:
			cur := ""
			if len(slides) > 0 && idx < len(slides) {
				cur = slides[idx]
			}
			slides, slideSec = currentSlides()
			idx = 0
			for i, s := range slides {
				if s == cur {
					idx = i
					break
				}
			}
			if cur == "" && !gallery && screenOn {
				showSlide(true)
			}
		case <-quietT.C:
			if au.CheckQuiet() && screenOn && !gallery {
				flashBadge()
			}
		case <-badgeT.C:
			if !gallery && base != nil && screenOn {
				present(base, false)
			}
		case <-galTimeout:
			if gallery {
				exitGallery()
			}
		case <-slideT.C:
			if screenOn && !gallery {
				idx++
				showSlide(true)
			}
			slideT.Reset(time.Duration(slideSec) * time.Second)
		case e := <-in.Out:
			logf("input: %v", e.Kind)
			switch e.Kind {
			case KeyHeart:
				au.Toggle()
				if screenOn {
					flashBadge()
				}
			case KeyPower:
				screenOn = !screenOn
				fb.Backlight(screenOn)
				if screenOn {
					resetSlide()
				}
			case KeyMiddle:
				if !screenOn {
					continue
				}
				if gallery {
					exitGallery()
				} else if len(slides) > 0 {
					gallery = true
					galPage = idx / 9
					drawGallery()
					galTimeout = time.After(60 * time.Second)
				}
			case SwipeNext, SwipePrev:
				if !screenOn {
					continue
				}
				d := 1
				if e.Kind == SwipePrev {
					d = -1
				}
				if gallery {
					pages := (len(slides) + 8) / 9
					galPage = ((galPage+d)%pages + pages) % pages
					drawGallery()
					galTimeout = time.After(60 * time.Second)
				} else {
					idx += d
					showSlide(true)
					resetSlide()
				}
			case Tap:
				if !screenOn || !gallery {
					continue
				}
				if e.X < galX0 || e.Y < galY0 {
					continue
				}
				cx := (e.X - galX0) / (galCell + galGap)
				cy := (e.Y - galY0) / (galCell + galGap)
				if cx > 2 || cy > 2 {
					continue
				}
				n := galPage*9 + cy*3 + cx
				if n < len(slides) {
					idx = n
					exitGallery()
				}
			}
		}
	}
}
