#!/system/bin/sh
# busybox udhcpc event script: apply the lease, set the default route,
# and publish DNS where the player looks for it (dhcp.wlan0.dns1).
B=/system/bin/busybox
case "$1" in
  deconfig)
    $B ifconfig "$interface" 0.0.0.0
    ;;
  bound|renew)
    $B ifconfig "$interface" "$ip" netmask "${subnet:-255.255.255.0}"
    if [ -n "$router" ]; then
      while $B route del default gw 0.0.0.0 dev "$interface" 2>/dev/null; do :; done
      for r in $router; do $B route add default gw "$r" dev "$interface"; break; done
    fi
    n=1
    for d in $dns; do
      setprop "dhcp.$interface.dns$n" "$d"; setprop "net.dns$n" "$d"
      n=$((n+1)); [ $n -gt 2 ] && break
    done
    ;;
esac
exit 0
