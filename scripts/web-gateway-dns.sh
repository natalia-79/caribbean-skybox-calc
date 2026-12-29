#!/bin/sh
# Point Nginx at the container's DNS server so the gateway is resolved per
# request. The web container can then start before, or without, the gateway.
set -eu

conf="${1:-/etc/nginx/conf.d/default.conf}"
resolv="${2:-/etc/resolv.conf}"

dns=$(awk '/^nameserver[[:space:]]/ { print $2; exit }' "$resolv" 2>/dev/null || true)
if [ -z "$dns" ]; then
  dns=127.0.0.11
fi
case "$dns" in
  *[!0-9A-Fa-f:.]*)
    echo "invalid DNS resolver address" >&2
    exit 1
    ;;
esac
case "$dns" in
  *:*) dns="[$dns]" ;;
esac

sed -i "s/__GATEWAY_DNS__/$dns/g" "$conf"
