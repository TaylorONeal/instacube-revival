# Getting in to an Instacube / Hashtag Cube

## 1. Plug in and look for adb

```bash
adb devices -l
```

On the units we've examined, the cube shows up straight away and **adbd already runs as root**, because
the shipped system is an Android *eng* build. Check:

```bash
adb shell id          # uid=0(root) means you're root
adb shell getprop ro.build.version.release   # 4.0.4
adb shell getprop ro.build.type              # eng
```

If that works, skip to [backup.md](backup.md), then [option-a-internal-player.md](option-a-internal-player.md).
You don't need a keyboard, a kiosk escape, or any exploit.

## 2. If `adb devices` shows nothing

Work through these in order:

1. **Cable.** Try a cable you know carries data.
2. **Does the computer see a USB device at all?** macOS: `system_profiler SPUSBDataType`; Linux: `lsusb`.
   - Nothing appears: it's the cable or the port. Try another of each.
   - A device appears (vendor `18d1`, `1f3a` Allwinner, or similar) but adb doesn't list it: add the
     vendor ID to `~/.android/adb_usb.ini` (one line, e.g. `0x18d1`), then
     `adb kill-server && adb devices`.
3. **"unauthorized"**: the cube is showing an "Allow USB debugging?" prompt. On these eng builds it
   normally doesn't, but if it does and the UI is alive, tap OK.
4. **USB debugging is off and the stock app is in the way** (we didn't hit this, but it's the usual
   situation on locked-down Android kiosks): plug a USB keyboard into the cube through a micro-USB OTG
   adapter and try to reach Android Settings (common shortcuts: `Esc`, `Win`+`B` for the browser, `Win`+`Esc`),
   then enable Developer options and USB debugging. This only works while the Android UI still runs.
   Untested on the cube.
5. **The Android UI never comes up and adb is off**: use FEL mode (below), or Option B.

## 3. FEL mode (USB recovery, touches nothing)

Every Allwinner chip has a boot ROM mode called FEL that accepts code over USB. It's the safety net if a
cube won't boot at all:

- Install [sunxi-tools](https://github.com/linux-sunxi/sunxi-tools) (`brew install sunxi-tools`,
  `apt install sunxi-tools`).
- Enter FEL: hold the button wired to the boot ROM's FEL pin while powering on (on many A13 tablets that's
  a volume key; on the cube try holding the heart or middle button while plugging in USB), or boot with no
  valid bootloader on card or NAND.
- `sunxi-fel version` should print `AWUSBFEX soc=00001625(A13)`.
- From there you can load U-Boot into RAM: `sunxi-fel uboot u-boot-sunxi-with-spl.bin`. Nothing is written
  to storage. See [linux-sunxi FEL](https://linux-sunxi.org/FEL) and
  [option-b-microsd-linux.md](option-b-microsd-linux.md).

We haven't had to use FEL on our unit, so the exact button for this board isn't confirmed. If you find it,
please send a PR.

## 4. Useful commands once you're in

```bash
adb shell getevent -l                       # press buttons / touch to see codes
adb shell cat /proc/partitions              # NAND layout
adb shell dumpsys activity activities | head -40   # what Android thinks is on screen
adb shell logcat -d | tail -100             # why it's crash-looping
adb shell ls /system/vendor/modules         # Wi-Fi driver (8188eu.ko)
```

Never `adb push` directly onto a path under `/dev`. On our unit a stray push replaced `/dev/null` (tmpfs)
with a regular file, which breaks things until a reboot or `mknod -m 666 /dev/null c 1 3`. Push to
`/data/local/tmp` and copy from there.
