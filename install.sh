#!/usr/bin/env bash
set -euo pipefail

case "$(uname -m)" in
  x86_64|amd64) bin=reality-tunnel-linux-amd64; sum=b40cd03415bc53e3cecf77644e71ed8b36270b84816b9bbe99360b023626d234 ;;
  aarch64|arm64) bin=reality-tunnel-linux-arm64; sum=cc5811335c22a54d3ceeada161eadca83d4c2f264bfb02f8657bcdc90a4160cf ;;
  armv7l|armv7) bin=reality-tunnel-linux-armv7; sum=4adcbe02b58479ed0ad41f2de6c7e46fc2d827812c28c47b1f02f31f53315d7d ;;
  *) echo "Unsupported CPU" >&2; exit 1 ;;
esac
[[ $(uname -s) == Linux && -d /run/systemd/system ]] || { echo "Requires Linux and systemd"; exit 1; }
(( EUID == 0 )) || { echo "Run as root"; exit 1; }
dir=/opt/reality-tunnel
install -d -m 755 "$dir"
tmp=$(mktemp "$dir/.new.XXXXXXXX")
trap 'rm -f -- "$tmp"' EXIT
curl -fSL --retry 3 --connect-timeout 15 --max-time 300 --proto "=https" --proto-redir "=https" "https://raw.githubusercontent.com/Cafe33/Reality-Tunnel/main/$bin" -o "$tmp"
printf '%s  %s\n' "$sum" "$tmp" | sha256sum -c -
chmod 755 "$tmp"
mv -T -- "$tmp" "$dir/reality-tunnel"
trap - EXIT
"$dir/reality-tunnel" version
echo 'Menu: /opt/reality-tunnel/reality-tunnel menu'
exec "$dir/reality-tunnel" start
