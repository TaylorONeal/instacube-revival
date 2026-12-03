#!/usr/bin/env bash
# Install the player on a rooted cube over adb (Option A in the docs).
#
#   scripts/install-player.sh path/to/config path/to/wpa.conf
#
# What it changes on the device (and how to undo each, see docs/option-a-internal-player.md):
#   /cache/cube/            config, wpa.conf (mode 600), udhcpc.sh, player (self-update copy)
#   /system/cube/           run.sh + player (stable fallback copy)      needs /system remounted rw
#   /system/etc/install-recovery.sh   one line appended; original kept as install-recovery.sh.orig
set -euo pipefail
ADB=${ADB:-adb}
HERE=$(cd "$(dirname "$0")/.." && pwd)
CFG=${1:?usage: install-player.sh <config> <wpa.conf>}
WPA=${2:?usage: install-player.sh <config> <wpa.conf>}
BIN=$HERE/player/build/player
[ -x "$BIN" ] || { echo "build first: (cd player && make)"; exit 1; }
grep -q 'REPLACE_WITH' "$CFG" && { echo "edit $CFG first (feed_url still has the placeholder)"; exit 1; }

$ADB wait-for-device
$ADB shell id | grep -q 'uid=0' || { echo "adbd is not root on this device; see docs/getting-in.md"; exit 1; }
sh_() { $ADB shell "$@" | tr -d '\r'; }

# Push to /data/local/tmp first: never 'adb push' straight onto a /dev path
# (a stray push once replaced /dev/null with a regular file).
T=/data/local/tmp
$ADB push "$BIN" $T/player
$ADB push "$HERE/player/device/run.sh" $T/run.sh
$ADB push "$HERE/player/device/udhcpc.sh" $T/udhcpc.sh
$ADB push "$CFG" $T/config
$ADB push "$WPA" $T/wpa.conf

B=/system/bin/busybox
sh_ "$B mkdir -p /cache/cube && $B cp $T/config $T/udhcpc.sh $T/player /cache/cube/ && $B cp $T/wpa.conf /cache/cube/wpa.conf && \
     chmod 600 /cache/cube/wpa.conf && chmod 755 /cache/cube/player /cache/cube/udhcpc.sh && rm $T/wpa.conf $T/config"

sh_ "mount -o remount,rw /system"
sh_ "$B mkdir -p /system/cube && $B cp $T/player $T/run.sh /system/cube/ && chmod 755 /system/cube/player /system/cube/run.sh"
HOOK='/system/bin/busybox nohup /system/bin/busybox setsid /system/cube/run.sh </dev/null >/dev/null 2>&1 &'
if ! sh_ "cat /system/etc/install-recovery.sh 2>/dev/null" | grep -q '/system/cube/run.sh'; then
  sh_ "[ -f /system/etc/install-recovery.sh.orig ] || $B cp -p /system/etc/install-recovery.sh /system/etc/install-recovery.sh.orig 2>/dev/null; \
       [ -f /system/etc/install-recovery.sh ] || { echo '#!/system/bin/sh' > /system/etc/install-recovery.sh; chmod 755 /system/etc/install-recovery.sh; }; \
       echo '$HOOK' >> /system/etc/install-recovery.sh"
fi
sh_ "mount -o remount,ro /system"
sh_ "rm -f $T/player $T/run.sh $T/udhcpc.sh"
echo "Installed. Start now without rebooting:"
echo "  $ADB shell \"$HOOK\""
echo "Logs: $ADB shell cat /cache/cube/run.log /cache/cube/player.log"
