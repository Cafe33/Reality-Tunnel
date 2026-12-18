#!/usr/bin/env bash
set -euo pipefail

case "$(uname -m)" in
  x86_64|amd64) bin=reality-tunnel-linux-amd64; sum=f3c791a70855b663976d3021ec80d717b279f1854fcf7be5c177ea044908e349 ;;
  aarch64|arm64) bin=reality-tunnel-linux-arm64; sum=42963733015568907e89aa2c7e96b33c15aba9b46311b397452e624cae5a70a0 ;;
  armv7l|armv7) bin=reality-tunnel-linux-armv7; sum=236f4c4cb99742386e877c89a5cbffe3ac3dceb073a5b046ab9f3642e62ffba5 ;;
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
