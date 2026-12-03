#!/system/bin/sh
# Cube supervisor. Started once per boot by /system/etc/install-recovery.sh (see docs/option-a-internal-player.md).
# Brings up Wi-Fi, keeps the clock sane, stops the broken Android UI, and keeps the player running.
#
# Kill switch: create /cache/cube/disable (adb shell touch /cache/cube/disable) and reboot.
# Keep Android running instead of stopping it: create /cache/cube/keep_android.
B=/system/bin/busybox
D=/cache/cube
W=/dev/cubew   # wpa_supplicant's dir (owned by uid 1010 "wifi")
R=/dev/cuber   # root-only state (pidfile)
LOG=$D/run.log

log() { echo "$($B date '+%m-%d %H:%M:%S') run: $*" >> $LOG; }

[ -f $D/disable ] && exit 0

# single instance
$B mkdir -p $R; $B chown 0:0 $R; $B chmod 700 $R
if [ -f $R/run.pid ] && [ -d /proc/$($B cat $R/run.pid 2>/dev/null) ]; then exit 0; fi
echo $$ > $R/run.pid
$B mkdir -p $D
[ -f $LOG ] && [ $($B stat -c %s $LOG) -gt 65536 ] && $B mv -f $LOG $LOG.1
log "start"

# Stop the Android UI so it stops fighting us for the framebuffer (and stops crash-looping on bad NAND).
# mediaserver stays up: stagefright needs it for audio.
if [ ! -f $D/keep_android ]; then
  for s in bootanim zygote surfaceflinger; do stop $s 2>/dev/null; done
  log "android ui stopped"
fi

# Clock: restore from the RTC if it holds a sane year (quiet hours and TLS need a real clock).
if [ "$($B date -u +%Y)" -lt 2025 ]; then
  ry=$($B hwclock -r -u 2>/dev/null | $B awk '{print $5}')
  if [ -n "$ry" ] && [ "$ry" -ge 2025 ] 2>/dev/null; then
    $B hwclock -s -u && log "clock from rtc: $($B date -u)"
  fi
fi

wifi_up() {
  [ -d /sys/class/net/wlan0 ] || insmod /system/vendor/modules/8188eu.ko 2>/dev/null
  n=0; while [ ! -d /sys/class/net/wlan0 ] && [ $n -lt 15 ]; do $B sleep 1; n=$((n+1)); done
  [ -d /sys/class/net/wlan0 ] || { log "no wlan0"; return 1; }
  $B ifconfig wlan0 up
  if ! $B pidof wpa_supplicant >/dev/null; then
    [ -f $D/wpa.conf ] || { log "no $D/wpa.conf"; return 1; }
    # fresh root-made dir each start, so nothing left behind by uid 1010 is followed
    $B rm -rf $W; $B mkdir -m 700 $W
    $B cp $D/wpa.conf $W/wpa.conf
    $B chown 1010:1010 $W/wpa.conf $W; $B chmod 600 $W/wpa.conf; $B chmod 770 $W
    /system/bin/wpa_supplicant -B -Dnl80211 -iwlan0 -c$W/wpa.conf >/dev/null 2>&1
    log "wpa_supplicant started rc=$?"
  fi
  return 0
}

have_ip() { $B ifconfig wlan0 2>/dev/null | $B grep -q 'inet addr'; }

net_loop() {
  while true; do
    if wifi_up && ! have_ip; then
      $B udhcpc -i wlan0 -s $D/udhcpc.sh -n -q -t 8 -T 3 >/dev/null 2>&1 && log "dhcp ok"
    fi
    # save the network-set clock to the RTC about hourly
    if [ "$($B date -u +%Y)" -ge 2025 ]; then
      t=$((${t:-30}+1)); [ $t -ge 30 ] && { $B hwclock -w -u 2>/dev/null; t=0; }
    fi
    if have_ip; then $B sleep 120; else $B sleep 20; fi
  done
}

net_loop &

while true; do
  P=$D/player; [ -x $P ] || P=/system/cube/player   # /cache copy self-updates; /system is the fallback
  if [ -x $P ]; then
    cd $D
    $P </dev/null >/dev/null 2>&1
    log "player exited rc=$?"
  else
    log "no player binary"
  fi
  $B sleep 3
done
