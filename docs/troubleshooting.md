# Troubleshooting the Instacube / Hashtag Cube

Every problem below happened to us at least once. Logs first:

```bash
adb shell cat /cache/cube/run.log          # supervisor: Wi-Fi, DHCP, player restarts
adb shell tail -100 /cache/cube/player.log # player: sync, audio, input, framebuffer
```

## Getting connected

| Symptom | Cause | Fix |
|---|---|---|
| `adb devices` lists nothing | charge-only cable, or a bad port | try a cable known to carry data; check `system_profiler SPUSBDataType` / `lsusb` |
| Device shows in USB list but not adb | adb doesn't know the vendor ID | add e.g. `0x18d1` or `0x1f3a` to `~/.android/adb_usb.ini`, `adb kill-server` |
| adb drops every 30 to 60 s | the Android framework is crash-looping and restarting services | normal on worn units; script retries, or `adb shell stop` first |
| `adb push` replaced something in `/dev` | pushed onto a device path | `adb shell mknod -m 666 /dev/null c 1 3`, or reboot. Push to `/data/local/tmp` instead |

## Boot

| Symptom | Cause | Fix |
|---|---|---|
| Stuck on the logo or boot animation forever | corrupted framework files on worn NAND, zygote crash-loops | expected on many units; install the player (Option A), which stops the UI |
| Player doesn't start after a cold boot | hook missing, or `/cache/cube/disable` exists | `adb shell cat /system/etc/install-recovery.sh`; `adb shell ls /cache/cube` |
| Player crash-loops after a self-update | bad new build | `adb shell rm /cache/cube/player`; the `/system/cube` copy takes over |
| Want Android back | | `scripts/uninstall-player.sh` |

## Screen

| Symptom | Cause | Fix |
|---|---|---|
| Image flickers or Android redraws over it | surfaceflinger still running | `adb shell stop surfaceflinger` (run.sh does this unless `keep_android` exists) |
| Text cut off at the sides | content outside x 100..700 | keep text in the visible square; check with the calibration slide |
| Black corners | bezel corners are rounded | keep content about 30 px in from the square's corners |
| Screen stays dark | backlight off via power button, or `/dev/disp` ioctl failed | press power; look for `disp ioctl` in player.log |
| Colors wrong (blue faces) | 16 bpp framebuffer or different channel order | `player -info` shows the bit offsets; the player reads them, so open an issue with the output |
| Slideshow shows the same few slides | feed never synced | see Feed below |

## Touch and buttons

| Symptom | Cause | Fix |
|---|---|---|
| Slides skip by themselves | phantom touches from an aged panel | the filter should catch it; look for `touch burst` in player.log, and tighten thresholds in `input.go` |
| Swipes go the wrong way | axes inverted | `invert_x=1` (and/or `invert_y`, `swap_xy`) in the config |
| Heart and middle swapped | different keylayout on your unit | swap `key_heart` / `key_middle` in the config; find codes with `adb shell getevent -l` |
| Button does nothing | unmapped code | player.log says `unmapped key code N` |

## Network

| Symptom | Cause | Fix |
|---|---|---|
| `no wlan0` in run.log | driver didn't load | `adb shell insmod /system/vendor/modules/8188eu.ko`; check `dmesg` |
| Never gets an IP | 5 GHz-only network, wrong password, or WPA3 | the RTL8188EUS is **2.4 GHz only** and WPA2 at best; use a 2.4 GHz SSID, ideally a guest network |
| Associates but no DNS | DHCP script didn't set it | player falls back to 1.1.1.1; check `adb shell getprop dhcp.wlan0.dns1` |
| `clock not set yet` forever | UDP 123 blocked | allow NTP on your network; the player tries Google, pool.ntp.org and Cloudflare by name and IP |
| TLS errors (`x509`) | clock wrong, or old CA bundle | fix the clock; rebuild with `make ca build` |

## Feed

| Symptom | Cause | Fix |
|---|---|---|
| `sync: no feed_url configured` | config missing | push `/cache/cube/config` |
| `feed_url invalid` | `http://` without `allow_http=1`, or a typo | use https, or set `allow_http=1` for LAN feeds |
| `http 404` on manifest | wrong token or path | open `https://<host>/status.json` to confirm the build ran; check the token |
| Daily cards stale | no rebuild today | run the refresh workflow by hand; GitHub pauses schedules after 60 idle days |
| Weather cards missing | Open-Meteo unreachable at build time | the build skips them and tries again next time |
| `low space` | `/cache` nearly full | fewer or smaller photos; delete `/cache/cube/feed` and let it resync |

## Audio

| Symptom | Cause | Fix |
|---|---|---|
| No music, player.log shows `track exited fast` | **sample rate above 88.2 kHz** (typically 192 kHz from ffmpeg's loudnorm) | re-encode at 44.1 kHz, see [media-specs.md](media-specs.md) |
| No music, nothing in the log | muted, or quiet hours, or clock invalid | press heart; check `quiet_start`/`quiet_end` and `tz_offset_minutes` |
| `stagefright` not found | different system image | use another player binary (Option B: `ogg123`) |
| Music plays at night | time zone or DST wrong | fix `tz_offset_minutes` and `dst` |
| Distorted sound | too loud for the speaker | normalize to about -18 LUFS with a 160 Hz high-pass |

## Backup

| Symptom | Cause | Fix |
|---|---|---|
| Two reads of a partition differ | failing NAND | keep both, re-read in chunks until two agree (see [backup.md](backup.md)) |
| Copy fails with timeouts on a Mac | the destination is in iCloud Drive and files were evicted | write to a local non-synced folder or an external drive |
| Image comes out short | USB dropped mid-read | check every image's size against `/proc/partitions` (KB x 1024) and redo short ones |
