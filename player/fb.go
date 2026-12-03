package main

import (
	"fmt"
	"image"
	"image/draw"
	"os"
	"syscall"
	"time"
	"unsafe"
)

const (
	fbioGetVScreenInfo = 0x4600
	fbioPutVScreenInfo = 0x4601
	fbioGetFScreenInfo = 0x4602
	fbioPanDisplay     = 0x4606
	fbioBlank          = 0x4611

	dispLCDOn  = 0x140
	dispLCDOff = 0x141
)

type FB struct {
	f           *os.File
	mem         []byte
	W, H        int
	VH          int
	Stride      int
	BPP         int
	var_        [160]byte
	ro, go_, bo uint32 // bit offsets
	rl, gl, bl  uint32 // lengths
	front       int    // page currently shown (0 or 1)
	pages       int
}

func ioctl(fd uintptr, req uintptr, arg unsafe.Pointer) error {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg))
	if e != 0 {
		return e
	}
	return nil
}

func u32(b []byte, off int) uint32 {
	return uint32(b[off]) | uint32(b[off+1])<<8 | uint32(b[off+2])<<16 | uint32(b[off+3])<<24
}
func put32(b []byte, off int, v uint32) {
	b[off], b[off+1], b[off+2], b[off+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
}

func OpenFB(path string) (*FB, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	fb := &FB{f: f}
	if err := ioctl(f.Fd(), fbioGetVScreenInfo, unsafe.Pointer(&fb.var_[0])); err != nil {
		return nil, fmt.Errorf("VSCREENINFO: %v", err)
	}
	var fix [80]byte
	if err := ioctl(f.Fd(), fbioGetFScreenInfo, unsafe.Pointer(&fix[0])); err != nil {
		return nil, fmt.Errorf("FSCREENINFO: %v", err)
	}
	v := fb.var_[:]
	fb.W, fb.H = int(u32(v, 0)), int(u32(v, 4))
	fb.VH = int(u32(v, 12))
	fb.BPP = int(u32(v, 24))
	fb.ro, fb.rl = u32(v, 32), u32(v, 36)
	fb.go_, fb.gl = u32(v, 44), u32(v, 48)
	fb.bo, fb.bl = u32(v, 56), u32(v, 60)
	smem := int(u32(fix[:], 20))
	fb.Stride = int(u32(fix[:], 44))
	if fb.Stride == 0 {
		fb.Stride = fb.W * fb.BPP / 8
	}
	fb.mem, err = syscall.Mmap(int(f.Fd()), 0, smem, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return nil, fmt.Errorf("mmap %d: %v", smem, err)
	}
	fb.pages = 1
	if fb.VH >= 2*fb.H && smem >= 2*fb.H*fb.Stride {
		fb.pages = 2
	}
	fb.front = int(u32(v, 20)) / max(fb.H, 1)
	if fb.front > 1 {
		fb.front = 0
	}
	return fb, nil
}

func (fb *FB) Info() string {
	return fmt.Sprintf("res %dx%d virt_h %d bpp %d stride %d mem %d pages %d R%d/%d G%d/%d B%d/%d front %d",
		fb.W, fb.H, fb.VH, fb.BPP, fb.Stride, len(fb.mem), fb.pages, fb.ro, fb.rl, fb.go_, fb.gl, fb.bo, fb.bl, fb.front)
}

// Frame is a native-format full-screen buffer.
type Frame struct {
	P32 []uint32
	P16 []uint16
}

func (fb *FB) NewFrame() *Frame {
	if fb.BPP == 32 {
		return &Frame{P32: make([]uint32, fb.W*fb.H)}
	}
	return &Frame{P16: make([]uint16, fb.W*fb.H)}
}

func (fb *FB) pack(r, g, b uint8) uint32 {
	return (uint32(r)>>(8-fb.rl))<<fb.ro | (uint32(g)>>(8-fb.gl))<<fb.go_ | (uint32(b)>>(8-fb.bl))<<fb.bo
}

// FromImage converts any image to a native frame, letterboxed and fit-scaled (nearest).
func (fb *FB) FromImage(img image.Image) *Frame {
	fr := fb.NewFrame()
	fb.DrawImage(fr, img, 0, 0, fb.W, fb.H, false)
	return fr
}

// DrawImage scales img into the rect (rx,ry,rw,rh) of fr. cover=true fills the
// rect and crops; cover=false fits and letterboxes (leaving the rest untouched).
func (fb *FB) DrawImage(fr *Frame, img image.Image, rx, ry, rw, rh int, cover bool) {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw == 0 || sh == 0 || rw <= 0 || rh <= 0 {
		return
	}
	// source window (sx0,sy0,cw,ch) and destination size (dw,dh)
	sx0, sy0, cw, ch := 0, 0, sw, sh
	dw, dh := rw, rh
	if cover {
		if sw*rh > sh*rw { // source wider: crop width
			cw = sh * rw / rh
			sx0 = (sw - cw) / 2
		} else {
			ch = sw * rh / rw
			sy0 = (sh - ch) / 2
		}
	} else {
		dw, dh = rw, rw*sh/sw
		if dh > rh {
			dh, dw = rh, rh*sw/sh
		}
	}
	ox, oy := rx+(rw-dw)/2, ry+(rh-dh)/2
	var rgba *image.RGBA
	ycc, isYCC := img.(*image.YCbCr)
	if !isYCC {
		rgba = image.NewRGBA(b)
		draw.Draw(rgba, b, img, b.Min, draw.Src)
	}
	xmap := make([]int, dw)
	for x := 0; x < dw; x++ {
		xmap[x] = b.Min.X + sx0 + x*cw/dw
	}
	for y := 0; y < dh; y++ {
		py := oy + y
		if py < 0 || py >= fb.H {
			continue
		}
		sy := b.Min.Y + sy0 + y*ch/dh
		row := py * fb.W
		for x := 0; x < dw; x++ {
			px := ox + x
			if px < 0 || px >= fb.W {
				continue
			}
			sx := xmap[x]
			var r, g, bl uint8
			if isYCC {
				yi := ycc.YOffset(sx, sy)
				ci := ycc.COffset(sx, sy)
				r, g, bl = yccToRGB(ycc.Y[yi], ycc.Cb[ci], ycc.Cr[ci])
			} else {
				o := rgba.PixOffset(sx, sy)
				r, g, bl = rgba.Pix[o], rgba.Pix[o+1], rgba.Pix[o+2]
			}
			fb.set(fr, row+px, fb.pack(r, g, bl))
		}
	}
}

func (fb *FB) set(fr *Frame, i int, p uint32) {
	if fr.P32 != nil {
		fr.P32[i] = p
	} else {
		fr.P16[i] = uint16(p)
	}
}

// FillRect paints a solid rect, clipped to the screen.
func (fb *FB) FillRect(fr *Frame, x0, y0, w, h int, r, g, b uint8) {
	p := fb.pack(r, g, b)
	for y := max(y0, 0); y < min(y0+h, fb.H); y++ {
		for x := max(x0, 0); x < min(x0+w, fb.W); x++ {
			fb.set(fr, y*fb.W+x, p)
		}
	}
}

// Clone copies a frame.
func (fr *Frame) Clone() *Frame {
	n := &Frame{}
	if fr.P32 != nil {
		n.P32 = append([]uint32(nil), fr.P32...)
	}
	if fr.P16 != nil {
		n.P16 = append([]uint16(nil), fr.P16...)
	}
	return n
}

func clamp8(v int32) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func yccToRGB(y, cb, cr uint8) (uint8, uint8, uint8) {
	yy := int32(y) << 16
	c1 := int32(cb) - 128
	c2 := int32(cr) - 128
	r := (yy + 91881*c2 + 1<<15) >> 16
	g := (yy - 22554*c1 - 46802*c2 + 1<<15) >> 16
	b := (yy + 116130*c1 + 1<<15) >> 16
	return clamp8(r), clamp8(g), clamp8(b)
}

func (fb *FB) back() int {
	if fb.pages == 2 {
		return 1 - fb.front
	}
	return 0
}

func (fb *FB) page32(p int) []uint32 {
	off := p * fb.H * fb.Stride
	n := fb.H * fb.Stride / 4
	return unsafe.Slice((*uint32)(unsafe.Pointer(&fb.mem[off])), n)
}
func (fb *FB) page16(p int) []uint16 {
	off := p * fb.H * fb.Stride
	n := fb.H * fb.Stride / 2
	return unsafe.Slice((*uint16)(unsafe.Pointer(&fb.mem[off])), n)
}

func (fb *FB) pan(p int) {
	put32(fb.var_[:], 16, 0)
	put32(fb.var_[:], 20, uint32(p*fb.H))
	if err := ioctl(fb.f.Fd(), fbioPanDisplay, unsafe.Pointer(&fb.var_[0])); err != nil {
		logf("pan: %v", err)
	}
	fb.front = p
}

func (fb *FB) writePage(p int, fr *Frame) {
	if fb.BPP == 32 {
		dst := fb.page32(p)
		sw := fb.Stride / 4
		for y := 0; y < fb.H; y++ {
			copy(dst[y*sw:y*sw+fb.W], fr.P32[y*fb.W:(y+1)*fb.W])
		}
	} else {
		dst := fb.page16(p)
		sw := fb.Stride / 2
		for y := 0; y < fb.H; y++ {
			copy(dst[y*sw:y*sw+fb.W], fr.P16[y*fb.W:(y+1)*fb.W])
		}
	}
}

// Show draws a frame immediately (back page then pan).
func (fb *FB) Show(fr *Frame) {
	p := fb.back()
	fb.writePage(p, fr)
	fb.pan(p)
}

func blend(a, b, t uint32) uint32 {
	it := 256 - t
	rb := (((a & 0xFF00FF) * it) + ((b & 0xFF00FF) * t)) >> 8 & 0xFF00FF
	g := (((a >> 8) & 0xFF00FF) * it) + (((b >> 8) & 0xFF00FF) * t)
	return rb | (g & 0xFF00FF00)
}

// Crossfade from a to b over d. Falls back to a cut on 16bpp or single page.
func (fb *FB) Crossfade(a, b *Frame, d time.Duration) {
	if a == nil || fb.BPP != 32 || fb.pages != 2 || d <= 0 {
		fb.Show(b)
		return
	}
	start := time.Now()
	sw := fb.Stride / 4
	for {
		el := time.Since(start)
		if el >= d {
			break
		}
		t := uint32(el * 256 / d)
		p := fb.back()
		dst := fb.page32(p)
		for y := 0; y < fb.H; y++ {
			ra := a.P32[y*fb.W : (y+1)*fb.W]
			rbb := b.P32[y*fb.W : (y+1)*fb.W]
			rd := dst[y*sw : y*sw+fb.W]
			for x := range rd {
				rd[x] = blend(ra[x], rbb[x], t)
			}
		}
		fb.pan(p)
	}
	fb.Show(b)
}

func (fb *FB) Fill(r, g, b uint8) *Frame {
	fr := fb.NewFrame()
	p := fb.pack(r, g, b)
	for i := range fr.P32 {
		fr.P32[i] = p
	}
	for i := range fr.P16 {
		fr.P16[i] = uint16(p)
	}
	return fr
}

// Backlight on/off via /dev/disp, FBIOBLANK fallback.
func (fb *FB) Backlight(on bool) {
	ok := false
	if d, err := os.OpenFile("/dev/disp", os.O_RDWR, 0); err == nil {
		args := [4]uint32{0, 0, 0, 0}
		req := uintptr(dispLCDOff)
		if on {
			req = dispLCDOn
		}
		if err := ioctl(d.Fd(), req, unsafe.Pointer(&args[0])); err == nil {
			ok = true
		} else {
			logf("disp ioctl %x: %v", req, err)
		}
		d.Close()
	}
	if !ok {
		var v uintptr = 4 // FB_BLANK_POWERDOWN
		if on {
			v = 0
		}
		_, _, e := syscall.Syscall(syscall.SYS_IOCTL, fb.f.Fd(), fbioBlank, v)
		if e != 0 {
			logf("fbblank: %v", e)
		}
	}
}
