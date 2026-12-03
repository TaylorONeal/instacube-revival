# Hardware (Instacube / Hashtag Cube)

Measured on a real unit (board marking T-736) by reading its kernel, `script.bin`, input devices and
partitions over adb. Other production runs may differ; if yours does, please open a PR.

## Summary

| Part | Fact | How we know |
|---|---|---|
| SoC | Allwinner **A13** (sun5i), single Cortex-A8 around 1 GHz | `/proc/cpuinfo`, `ro.board.platform` |
| RAM | about 384 MB usable (marketing said 256 MB) | `/proc/meminfo` |
| PMIC / RTC | AXP209 power chip, PCF8563 real-time clock (`/dev/rtc0`) | kernel log, `/sys/class/rtc` |
| OS on flash | Android **4.0.4** (IMM76D), an *eng* build, so **adbd runs as root** | `getprop` |
| USB | micro-USB device port, enumerates as `18d1:0003` | `system_profiler` / `lsusb` |
| Storage | 4 GB raw NAND, Allwinner `nand` driver, partitions `nanda` .. `nandj` | `/proc/partitions` |
| Screen | 800x600 RGB panel, about 57 Hz. Framebuffer `fb0` is 32 bpp with an 800x1200 virtual size (two pages, so you can double-buffer by panning) | `FBIOGET_VSCREENINFO` |
| Visible area | The bezel shows only the **centered 600x600 square (x 100..699, y 0..599)**, with rounded corners | calibration slide, see below |
| Backlight | No `/sys/class/backlight`. Use the Allwinner `/dev/disp` ioctls (`DISP_CMD_LCD_ON` 0x140 / `OFF` 0x141), or `FBIOBLANK` as a fallback | trial |
| Touch | FocalTech **FT5x06** capacitive, 5 points, I2C1 at 0x38, `/dev/input/event2`. Both axes are inverted relative to the screen on our unit. Hidden HOME/BACK/MENU/SEARCH touch zones sit just past the screen edge (`ctp_Tkey_pos` in script.bin) | `getevent -p`, script.bin |
| Buttons | **left = power** (AXP209, `KEY_POWER` 116), **heart = 115**, **middle = 114** (they arrive as `KEY_VOLUMEUP`/`KEY_VOLUMEDOWN`) | `getevent -l` |
| Audio | A13 internal codec, speaker amplifier enabled by GPIO **PG10** (`audio_pa_ctrl`). AudioFlinger output runs at 44.1 kHz | script.bin, live test |
| Wi-Fi | Realtek **RTL8188EUS**, a USB dongle on the internal USB host, **2.4 GHz only**. Module `/system/vendor/modules/8188eu.ko`, stock uses `wpa_supplicant -Dnl80211` | `lsmod`, `/system/vendor` |
| Accelerometer | mxc622x present, unused by us | kernel log |
| microSD | `mmc0` is wired and enabled in script.bin (card detect on PG00), but there's no slot reachable from outside. It's internal, so you'd have to open the case | script.bin |
| Vibration | none | |

## The visible area

The panel is 800x600, but the cube's front only reveals a square. To find yours, show
`feed/samples/calibration-800x600.jpg` (red outside x 100..700, green inside, rulers every 50 px):

```bash
adb push feed/samples/calibration-800x600.jpg /data/local/tmp/cal.jpg
adb shell /cache/cube/player -draw /data/local/tmp/cal.jpg     # after installing the player
```

On our unit no red was visible on any side, and the bezel's rounded corners clipped the green square's
corners. Design rules that follow from that:

- Render every slide at **800x600**, but put everything important inside **x 100..700**.
- Keep text and faces about **30 px in from the square's corners**.
- Fill the hidden side strips with a blurred copy of the image or with art, never black (black edges show
  at an angle).

## Buttons

The stock app (package `com.numatter.cube`) treated the heart button as "like" and the middle button as
"carousel", with 500 ms holds for extra functions. The player in this repo maps:

| Button | Tap |
|---|---|
| Heart | mute / unmute music (shows a small badge) |
| Middle | open / close a 3x3 gallery (swipe to page, tap a photo to jump to it) |
| Power | screen off / on (the player handles it; Android isn't running) |

There are two keylayout files on the stock system (`sun4i-keyboard.kl` and a `.bak`) that swap the
heart and middle codes. The kernel codes above are what `getevent` reports on our unit. If your buttons
come out swapped, set `key_heart` / `key_middle` in the player config.

## Touch quirks

Aged panels throw **phantom touches**: on our unit the touch controller fired about 80 interrupts in a
minute with nobody in the room. The player's filter (see `player/input.go`) accepts a swipe only if:

- horizontal travel is at least 120 px and more than 1.5x the vertical travel,
- it lasts 80 to 800 ms,
- no single step "teleports" more than 200 px,
- it's at least 3 s since the last accepted swipe,
- and there haven't been 3+ releases in the last 2 s (that's a burst, which suppresses touch for 3 s).

Touch can never unmute the speaker, so a ghost burst at 3 AM can't start the music.

## Audio

- `stagefright -a -o file.ogg` (stock Android media tool) plays audio through mediaserver. There's no
  `tinyplay` or ALSA userland on the stock image.
- **The output runs at 44.1 kHz and rejects any track above twice that** ("Sample rate out of range",
  status -22), *silently* from the user's point of view. Encode at 44.1 kHz or 48 kHz. See
  [media-specs.md](media-specs.md).
- Keep mediaserver running even when you stop the rest of Android.

## Storage and wear

The NAND in these units is now 10+ years old. On ours:

- repeat reads of the same partition returned different data (`recovery` and `cache` especially),
- `/data` had remounted read-only,
- 7 of 63 framework files read back corrupted, including `framework-res.apk`, so zygote crash-loops
  and the Android UI never appears (you see the boot logo or animation forever).

This is why the player draws to the framebuffer directly and keeps its working files on `/cache`
(small, separate, still writable), with a stable copy on `/system`. It's also why
[backup.md](backup.md) reads every partition twice.

## Boot chain (for Option B)

Allwinner's boot ROM tries the **microSD slot (mmc0) before NAND**, and falls back to **FEL** (a USB
recovery mode) if neither boots. So a correctly prepared card boots instead of the internal flash
without modifying it, and `sunxi-fel` can load code over USB without touching storage at all.
Background: [linux-sunxi BROM](https://linux-sunxi.org/BROM), [FEL](https://linux-sunxi.org/FEL).

## Partition map

This is the standard Allwinner Android 4.0 layout. On our unit `nandj` was the 2.5 GB user storage and
`nanda` held the bootloader files including the power-on logo; the rest follow the usual pattern.

| Name | Role |
|---|---|
| nanda | bootloader files, including the power-on logo images |
| nandb | env |
| nandc | boot (kernel + ramdisk) |
| nandd | system |
| nande | data |
| nandf | misc |
| nandg | recovery |
| nandh | cache |
| nandi | private |
| nandj | user storage (`/sdcard`, about 2.5 GB) |

Check yours with `adb shell cat /proc/partitions` and `adb shell mount`. Don't assume.
