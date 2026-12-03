package main

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// cubeDir holds everything the player writes: config, feed cache, logs.
// /cache is a separate NAND partition that stays writable even when /data
// has gone read-only on a worn-out unit.
const cubeDir = "/cache/cube"

// Config is read from /cache/cube/config (key=value, # comments).
// See player/device/config.example for every key.
type Config struct {
	FeedURL   string
	AllowHTTP bool // allow http:// feeds (LAN only; https is the default)
	Autoplay  bool // start music automatically outside quiet hours
	InvertX   bool
	InvertY   bool
	SwapXY    bool

	// Local time without tzdata: a fixed UTC offset plus an optional DST rule.
	TZOffsetMinutes int    // e.g. -300 for UTC-5
	DST             string // "us", "eu" or "none"

	// Quiet hours (local time). Music auto-mutes from QuietStart until QuietEnd.
	// Set both to the same value to disable.
	QuietStart int
	QuietEnd   int

	// Linux key codes for the three top buttons (see docs/hardware.md).
	KeyHeart  uint16
	KeyMiddle uint16
	KeyPower  uint16
}

func truthy(v string) bool { return v == "1" || v == "true" || v == "yes" }

func atoiDef(v string, def int) int {
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func loadConfig() Config {
	c := Config{
		Autoplay: true, DST: "none",
		QuietStart: 22, QuietEnd: 8,
		KeyHeart: 115, KeyMiddle: 114, KeyPower: 116,
	}
	f, err := os.Open(cubeDir + "/config")
	if err != nil {
		return c
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "feed_url":
			c.FeedURL = v
		case "allow_http":
			c.AllowHTTP = truthy(v)
		case "autoplay":
			c.Autoplay = truthy(v)
		case "invert_x":
			c.InvertX = truthy(v)
		case "invert_y":
			c.InvertY = truthy(v)
		case "swap_xy":
			c.SwapXY = truthy(v)
		case "tz_offset_minutes":
			c.TZOffsetMinutes = atoiDef(v, 0)
		case "dst":
			c.DST = strings.ToLower(v)
		case "quiet_start":
			c.QuietStart = atoiDef(v, c.QuietStart)
		case "quiet_end":
			c.QuietEnd = atoiDef(v, c.QuietEnd)
		case "key_heart":
			c.KeyHeart = uint16(atoiDef(v, int(c.KeyHeart)))
		case "key_middle":
			c.KeyMiddle = uint16(atoiDef(v, int(c.KeyMiddle)))
		case "key_power":
			c.KeyPower = uint16(atoiDef(v, int(c.KeyPower)))
		}
	}
	if c.FeedURL != "" {
		addSecret(c.FeedURL) // never print the feed URL to logs
	}
	return c
}
