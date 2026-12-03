# Option A: the native player on the internal chip (Instacube / Hashtag Cube)

This is the route we took. No case opening, about an evening of work, and every change is reversible.

## Why a native binary instead of an Android app

- On worn units the Android framework is corrupted and never finishes booting, so an APK can't run at all.
- Even on healthy units, Android 4.0 with about 384 MB of RAM is slow, its TLS can't talk to modern
  servers, and the hidden HOME/BACK touch zones past the screen edge make a kiosk app fiddly.
- A static Go binary draws straight to `/dev/graphics/fb0`, reads `/dev/input/event*`, plays audio with
  the stock `stagefright` tool, and needs nothing from Android except the kernel, `mediaserver`, the Wi-Fi
  module and busybox.

## What gets installed

| Path on the cube | What | Why there |
|---|---|---|
| `/system/cube/player` | stable copy of the player | survives `/cache` being wiped |
| `/system/cube/run.sh` | supervisor | started at boot |
| `/system/etc/install-recovery.sh` | one line appended that starts `run.sh` | init runs this script once per boot as root (service `flash_recovery`) |
| `/system/etc/install-recovery.sh.orig` | the original script | for undo |
| `/cache/cube/player` | self-updating copy (preferred when present) | `/cache` stays writable |
| `/cache/cube/config` | settings, see `player/device/config.example` | |
| `/cache/cube/wpa.conf` | Wi-Fi network, mode 600 | never in git |
| `/cache/cube/udhcpc.sh` | DHCP lease handler | |
| `/cache/cube/feed/` | cached manifest, slides, audio | offline playback |
| `/cache/cube/player.log`, `run.log` | logs (rotated, feed URL scrubbed) | |
| `/cache/cube/disable` | create this to stop the supervisor at next boot | kill switch |
| `/cache/cube/keep_android` | create this to leave the Android UI running | for healthy units |

## Steps

### 1. Build

```bash
cd player
make            # Go 1.22+. Downloads a current CA bundle once, builds build/player (static, ARMv7)
make test       # unit tests (time zone rules, path validation)
```

### 2. Configure

```bash
cp device/config.example ~/cube-config      # set feed_url, time zone, quiet hours
cp device/wpa.conf.example ~/cube-wpa.conf  # your 2.4 GHz network
```

Keep both files out of any repository. Set `tz_offset_minutes` to your standard-time offset from UTC and
`dst` to `us`, `eu` or `none`. (The player can't use tzdata on this system, so it applies DST rules itself.)

### 3. Try it before installing

```bash
adb push build/player /data/local/tmp/player
adb shell /data/local/tmp/player -info                                 # framebuffer details
adb push ../feed/samples/calibration-800x600.jpg /data/local/tmp/cal.jpg
adb shell /data/local/tmp/player -draw /data/local/tmp/cal.jpg         # draws one image and exits
```

If Android is still drawing over it, stop the UI first: `adb shell stop` (or `stop zygote`).

### 4. Install

```bash
../scripts/install-player.sh ~/cube-config ~/cube-wpa.conf
```

Then start it without rebooting (the script prints the exact command), and watch:

```bash
adb shell tail -f /cache/cube/player.log
```

Expected first lines: `player <version> starting`, `fb: res 800x600 ...`, `input: touch ...`,
then `clock set from ...` once Wi-Fi is up, then `sync: ok theme=... slides=N`.

### 5. Cold-boot test

Unplug power, plug it back in, and wait about a minute. You should see the original power-on logo, then
the slideshow. If not, check `adb shell cat /cache/cube/run.log`.

## What run.sh does at boot

1. Exits if `/cache/cube/disable` exists, or if another copy is running (pidfile in a root-only dir).
2. Stops `bootanim`, `zygote` and `surfaceflinger` (unless `keep_android` exists). `mediaserver` keeps running for audio.
3. If the system clock says it's before 2025, restores the time from the RTC.
4. Loads `8188eu.ko`, starts `wpa_supplicant` (as the `wifi` user, from a fresh root-made directory each
   time), and gets a lease with busybox `udhcpc`. It re-checks every 20 s while offline and every 2 min online.
5. Writes the network-set clock back to the RTC about hourly, so the next cold boot starts with a sane time.
6. Runs the player, and restarts it 3 s after it exits (including after a self-update).

## How the player behaves

- **Slides**: plays `manifest.slides` in order, `slide_seconds` each, with a 1 s crossfade. On start it
  picks a position from the wall clock so a restart doesn't always begin at slide 1.
- **Sync**: fetches the manifest on start and every `refresh_after_seconds` (minimum 5 min, default 6 h),
  with backoff on errors. Photo slides named `p-*` are fetched once and kept. `card-*` slides are re-fetched
  whenever `generated` changes. Audio is checked against `sha256`. Files no longer listed are deleted.
  It stops downloading if `/cache` has less than 20 MB free.
- **Clock**: SNTP against several servers (by name and by IP, in case DNS is broken).
- **Music**: with `autoplay=1` it starts playing right away, even before the clock is set. Once the clock is
  valid, quiet hours apply. Entering quiet hours mutes. Leaving them unmutes only if the mute was automatic. A manual mute
  (heart button) stays until you press heart again or the player restarts.
- **Self-update**: if the manifest has `"player": {"url": "...", "sha256": "..."}` and the hash differs
  from the running binary, it downloads, verifies, swaps `/cache/cube/player`, and exits so `run.sh`
  restarts it. If the new build crash-loops, delete `/cache/cube/player` and the `/system` copy takes over.

## Updating by hand

```bash
make && adb push build/player /data/local/tmp/player && \
adb shell "cp /data/local/tmp/player /cache/cube/player && chmod 755 /cache/cube/player && busybox pkill -f cube/player"
```

## Undo

```bash
scripts/uninstall-player.sh          # restores install-recovery.sh, removes /system/cube
adb shell rm -rf /cache/cube         # optional: removes config, Wi-Fi password and cache
```

If your NAND is healthy, Android comes back as it was. If it was already crash-looping, it goes back to
crash-looping. That's the flash wear, not this project.

## Running the cube with no feed

Leave `feed_url` out of the config and push slides yourself:

```bash
adb shell mkdir -p /cache/cube/feed
adb push my-slides/*.jpg /cache/cube/feed/
adb push manifest.json /cache/cube/feed/manifest.json   # {"slides": ["a.jpg","b.jpg"], "slide_seconds": 20}
```

The player still sets the clock over SNTP so quiet hours work.
