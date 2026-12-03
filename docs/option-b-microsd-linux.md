# Option B: boot mainline Linux from a microSD card (Instacube / Hashtag Cube)

> [!NOTE]
> **We didn't build this.** It's written from the hardware facts we measured ([hardware.md](hardware.md)),
> the cube's `script.bin`, and public linux-sunxi / U-Boot documentation. Expect to debug. If you get it
> working, a PR with your device tree would help everyone.

## Why you might want it

- **The internal flash is never used again.** No more worrying about worn NAND, and the original
  software stays exactly as it was, so pulling the card returns the cube to stock.
- **A modern, maintained OS.** Current kernel, current TLS, real package manager, Python, whatever you like.
- **The same player works.** It's a Linux framebuffer program. Point it at `/dev/fb0` and the evdev
  devices, and swap `stagefright` for `aplay` / `ogg123` (one line in `player/audio.go`).

The cost: opening the case, finding the internal card slot, and writing a device tree for this board.

## How booting works on the A13

The A13 boot ROM checks for a bootable **microSD in mmc0 first**, then NAND, then falls back to **FEL**
(USB recovery). A card with U-Boot written at the 8 KB offset wins over the internal flash without
modifying it. ([linux-sunxi: BROM](https://linux-sunxi.org/BROM),
[U-Boot: Allwinner boards](https://docs.u-boot-project.org/en/latest/board/allwinner/sunxi.html))

On our unit `script.bin` enables `mmc0` with card detect on PG00, but there's no slot reachable from
outside, so it's inside the case.

## Hardware you'll describe in the device tree

| Block | Mainline driver | Details from our unit |
|---|---|---|
| SoC | `sun5i-a13.dtsi` | Allwinner A13 |
| PMIC | `axp20x` (AXP209 on I2C0) | power button = `KEY_POWER` |
| Display | `sun4i-drm` + `simple-panel` / `panel-dpi` | 800x600 RGB, about 41 MHz pixel clock, about 57 Hz. Copy exact timings from `script.bin` (`lcd_x`, `lcd_y`, `lcd_dclk_freq`, `lcd_ht`, `lcd_hbp`, `lcd_vt`, `lcd_vbp`, `lcd_hv_hspw`, `lcd_hv_vspw`) |
| Backlight | `pwm-backlight` | check `lcd_pwm` / `lcd_bl_en` pins in `script.bin` |
| Touch | `edt-ft5x06` | I2C1, address 0x38, IRQ on PB10, 800x600, both axes inverted (`touchscreen-inverted-x`, `touchscreen-inverted-y`) |
| Heart / middle buttons | `sun4i-lradc-keys` | arrive as volume up / volume down; map them to whatever you like |
| Audio | `sun4i-codec` | speaker amp enable on **PG10** (`allwinner,pa-gpios`) |
| Wi-Fi | `rtl8xxxu` (in mainline) | RTL8188EUS on the internal USB host, 2.4 GHz only. Firmware `rtlwifi/rtl8188eufw.bin` from linux-firmware |
| RTC | `rtc-pcf8563` | on I2C |
| microSD | `sunxi-mmc` | mmc0, card detect PG00 |

## Getting the board's facts out of script.bin

Allwinner's legacy kernels configure the board from a binary blob, `script.bin`, in the bootloader
partition. Decode it with sunxi-tools:

```bash
sudo mount -o loop,ro partitions/nanda.img /mnt       # from your backup (backup.md)
bin2fex /mnt/script.bin > cube.fex                     # sunxi-tools
grep -A30 '^\[lcd0_para\]' cube.fex                    # panel timings
grep -A20 '^\[ctp_para\]' cube.fex                     # touch
grep -A10 '^\[audio_para\]' cube.fex                   # speaker amp pin
```

## Building

### U-Boot

Start from an existing A13 tablet config, then fix the LCD settings:

```bash
git clone https://source.denx.de/u-boot/u-boot.git && cd u-boot
make CROSS_COMPILE=arm-linux-gnueabihf- q8_a13_tablet_defconfig
make CROSS_COMPILE=arm-linux-gnueabihf- menuconfig
#   ARM architecture -> LCD panel timing details: CONFIG_VIDEO_LCD_MODE from lcd0_para
#   DRAM settings: copy dram_clk, dram_zq etc. from [dram_para] in cube.fex if the Q8 values don't boot
make CROSS_COMPILE=arm-linux-gnueabihf- -j$(nproc)
```

Test it **without writing anything** using FEL: `sunxi-fel -v uboot u-boot-sunxi-with-spl.bin`.
If you get a U-Boot prompt on the serial console (or the screen), DRAM is right.

### Kernel and device tree

- Base your DTS on `sun5i-a13-q8-tablet.dts` (in mainline `arch/arm/boot/dts/allwinner/`) and change
  the panel, touch, buttons and PA pin to the values above.
- Enable at least: `DRM_SUN4I`, `DRM_PANEL_SIMPLE`, `TOUCHSCREEN_EDT_FT5X06`, `KEYBOARD_SUN4I_LRADC`,
  `SND_SUN4I_CODEC`, `RTL8XXXU`, `RTC_DRV_PCF8563`, `MFD_AXP20X_I2C`, `INPUT_AXP20X_PEK`.
- Or start from a distribution that still builds sun5i, such as Armbian's community builds or Buildroot's
  sunxi configs. Debian's `armhf` kernel also ships sun5i device trees.

### The card

```bash
# 1 MB gap for U-Boot, then one ext4 root partition
sudo dd if=u-boot-sunxi-with-spl.bin of=/dev/sdX bs=1024 seek=8
sudo sfdisk /dev/sdX <<< '2048,,L'
sudo mkfs.ext4 /dev/sdX1    # then install your rootfs, kernel zImage, DTB and a boot.scr
```

## Running the player on Linux

Changes compared to the Android setup:

- Framebuffer is `/dev/fb0` (the player already falls back to it). With DRM, enable fbdev emulation
  (`CONFIG_DRM_FBDEV_EMULATION`).
- Backlight: write to `/sys/class/backlight/*/bl_power` instead of the `/dev/disp` ioctl (edit `Backlight()`
  in `player/fb.go`).
- Audio: replace the `stagefright -a -o` command in `player/audio.go` with `ogg123 -q` or
  `gst-play-1.0`. ALSA handles resampling, so the 44.1 kHz rule relaxes, but keep it anyway.
- Wi-Fi, DHCP and the clock: use the distro's tools (NetworkManager or `wpa_supplicant` + `systemd-networkd`,
  `systemd-timesyncd`) and run the player as a systemd service instead of `run.sh`.
- Change `cubeDir` in `player/config.go` to something like `/var/lib/cube`.

## Without opening the case: FEL booting

FEL can load U-Boot, a kernel, a DTB and an initramfs straight into RAM over USB, so you can boot Linux
from your computer every time without a card. That's great for developing the device tree, and impractical
as a permanent setup (it needs the computer at every power-up). See [linux-sunxi FEL/USBBoot](https://linux-sunxi.org/FEL/USBBoot).
