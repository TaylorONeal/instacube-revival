#!/usr/bin/env bash
# READ-ONLY backup of an Instacube / Hashtag Cube over adb, before you change anything.
# There is no firmware download anywhere for this device: this backup is the only copy that will ever exist.
#
#   scripts/backup.sh [dest-dir]
#
# Writes to the device only under /sdcard/cube-backup-tmp/ (screenshot), and deletes that at the end.
# Put dest-dir on a local or external disk, NOT a cloud-synced folder (iCloud "Optimize Storage",
# OneDrive Files On-Demand and friends can evict files while a multi-GB dump is still being written).
set -uo pipefail
ADB=${ADB:-adb}
DEST=${1:-./cube-backup}/$(date -u +%Y%m%dT%H%M%SZ)
mkdir -p "$DEST"/{info,intro,apks,partitions}
cd "$DEST"
LOG=commands.log
run() { echo "\$ $*" >> $LOG; "$@" 2>>$LOG; }
sh_() { $ADB shell "$@" | tr -d '\r'; }

$ADB wait-for-device
echo "device: $($ADB get-serialno)" | tee -a $LOG

# --- fingerprint ---
for c in "getprop" "cat /proc/cpuinfo" "cat /proc/meminfo" "cat /proc/partitions" "cat /proc/mtd" "mount" "df" \
         "id" "ls -la /dev/block/" "pm list packages -f" "getevent -p" "uname -a" "ls -la /system/media" \
         "dumpsys window displays"; do
  f="info/$(echo "$c" | tr ' /' '__' | cut -c1-60).txt"
  echo "\$ $c" >> $LOG; sh_ "$c" > "$f" 2>>$LOG
done
ROOT=no; sh_ id | grep -q 'uid=0' && ROOT=yes
echo "root: $ROOT" | tee -a $LOG

# --- what's on screen + the intro images ---
sh_ "mkdir -p /sdcard/cube-backup-tmp && screencap -p /sdcard/cube-backup-tmp/screen.png"
run $ADB pull /sdcard/cube-backup-tmp/screen.png intro/screen.png
for p in /system/media/bootanimation.zip /data/local/bootanimation.zip /initlogo.rle /system/media/initlogo.rle; do
  run $ADB pull "$p" "intro/$(echo "$p" | tr '/' '_' | sed 's/^_//')"
done

# --- every APK, then whole trees (permission errors are logged, not fatal) ---
sh_ "pm list packages -f" | sed 's/^package://' | while IFS='=' read -r apk pkg; do
  [ -n "$pkg" ] && run $ADB pull "$apk" "apks/$pkg.apk"
done
run $ADB pull /system system
run $ADB pull /sdcard sdcard

# --- raw partition images (root only) ---
if [ "$ROOT" = yes ]; then
  sh_ "cat /proc/partitions" | awk 'NR>2 && $4 ~ /^(nand[a-z]+|mmcblk[0-9]+p[0-9]+|mtdblock[0-9]+)$/ {print $4, $3}' |
  while read -r name kb; do
    echo "imaging $name (${kb} KB)" | tee -a $LOG
    # Two reads; a worn NAND can return different data each time. Keep both if they differ.
    $ADB exec-out "dd if=/dev/block/$name bs=65536 2>/dev/null" > "partitions/$name.img"
    $ADB exec-out "dd if=/dev/block/$name bs=65536 2>/dev/null" > "partitions/$name.read2.img"
    if cmp -s "partitions/$name.img" "partitions/$name.read2.img"; then
      rm "partitions/$name.read2.img"; echo "  $name: two reads match" | tee -a $LOG
    else
      echo "  $name: READS DIFFER (failing NAND?) kept both copies" | tee -a $LOG
    fi
  done
else
  echo "no root: skipping raw partition images" | tee -a $LOG
fi

sh_ "rm -rf /sdcard/cube-backup-tmp"
find . -type f ! -name SHA256SUMS.txt -print0 | xargs -0 shasum -a 256 > SHA256SUMS.txt
echo "done: $DEST  ($(du -sh . | cut -f1))"
echo "Next: copy this folder to a second disk and run 'shasum -a 256 -c SHA256SUMS.txt' there."
