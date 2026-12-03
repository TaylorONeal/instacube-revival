#!/usr/bin/env bash
# Undo scripts/install-player.sh. The Android UI comes back only if your NAND is healthy.
set -euo pipefail
ADB=${ADB:-adb}
B=/system/bin/busybox
$ADB shell "touch /cache/cube/disable; $B pkill -f /system/cube/run.sh; $B pkill -f cube/player" || true
$ADB shell "mount -o remount,rw /system && \
  if [ -f /system/etc/install-recovery.sh.orig ]; then $B cp -p /system/etc/install-recovery.sh.orig /system/etc/install-recovery.sh; \
  else $B sed -i '/system\/cube\/run.sh/d' /system/etc/install-recovery.sh; fi && \
  $B rm -rf /system/cube && mount -o remount,ro /system"
echo "Removed the boot hook and /system/cube. /cache/cube (config, Wi-Fi, cached feed) is left in place:"
echo "  $ADB shell rm -rf /cache/cube    # to remove it too (deletes the saved Wi-Fi password)"
