# Back up the cube first (Instacube / Hashtag Cube)

There is **no firmware download for this device anywhere**. If your cube still has its original software,
a backup is the only copy of it that will ever exist. Make one before changing anything, even if you're
sure you'll never want the old app back. It also preserves the power-on logo and boot animation, which a lot
of people turn out to be fond of.

## What you need

- A micro-USB cable that **carries data** (many bundled cables are charge-only; one that has moved files
  to an old Android phone will do).
- `adb` (Android platform-tools): `brew install --cask android-platform-tools`, `apt install adb`, or the
  Android SDK.
- About 8 GB free on a **local or external disk**.

> [!WARNING]
> Don't write the backup into a cloud-synced folder (iCloud Drive "Desktop & Documents", OneDrive, Dropbox
> with on-demand files). Those can evict a file to the cloud while a multi-gigabyte dump is still being
> written, and reads time out mid-copy. An external drive or a plain local folder is best. Keep two copies.

## Run it

```bash
adb devices -l                 # the cube should be listed (see getting-in.md if not)
scripts/backup.sh /Volumes/MyDrive/cube-backup
```

The script only reads, except for one temporary screenshot under `/sdcard/cube-backup-tmp/` that it
deletes at the end. It saves:

| Folder | Contents |
|---|---|
| `info/` | getprop, cpuinfo, meminfo, partitions, mounts, packages, input devices, display info |
| `intro/` | a screenshot of what's on screen, the boot animation zip, `initlogo.rle` if present |
| `apks/` | every installed APK, named by package |
| `system/` | the `/system` tree as files |
| `sdcard/` | user storage (cached photos and videos from the old app usually live here) |
| `partitions/` | raw images of every NAND partition (only if adb is root) |
| `SHA256SUMS.txt` | checksums of everything |

## Worn flash: read twice

The script images each partition twice and compares. If the two reads differ, your NAND is failing; it
keeps both copies and says so. On our unit `system` and `boot` read back identically, while `recovery`
and `cache` didn't. For a really flaky partition you can go further: read in chunks and re-read each chunk
until two reads agree, then concatenate. That's slow, but it's how we got a clean 2.5 GB user-storage image
through a USB connection that dropped every 40 seconds (the crash-looping Android framework kept
resetting adbd).

## Verify on the second disk

```bash
rsync -a cube-backup/ /Volumes/OtherDrive/cube-backup/
cd /Volumes/OtherDrive/cube-backup/<timestamp> && shasum -a 256 -c SHA256SUMS.txt
```

All lines should end in `OK`.

## Finding the intro images

- **Power-on logo** (before Linux starts): it's in the bootloader partition (`nanda`). Mount the image
  (`sudo mount -o loop,ro partitions/nanda.img /mnt`) and look for `.bmp` files.
- **Kernel splash**: `initlogo.rle` in the root of the ramdisk or `/system/media`. Convert with
  `ffmpeg -f rawvideo -pix_fmt rgb565le -s 800x600 -i initlogo.rle initlogo.png` (RLE-decode it first
  if ffmpeg complains; it's run-length-encoded RGB565).
- **Boot animation**: `system/media/bootanimation.zip` holds numbered PNG frames and a `desc.txt`.

## Privacy note about your backup

The backup can contain old login tokens for the original app, cached pictures from whoever's account the
cube was linked to, and the Wi-Fi password the cube last used. Keep it private, and never commit it to a
repository or upload it anywhere public.
