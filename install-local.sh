#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "$0")"
case "$(uname -m)" in
  x86_64|amd64) bin=reality-tunnel-linux-amd64; sum=b40cd03415bc53e3cecf77644e71ed8b36270b84816b9bbe99360b023626d234 ;;
  aarch64|arm64) bin=reality-tunnel-linux-arm64; sum=cc5811335c22a54d3ceeada161eadca83d4c2f264bfb02f8657bcdc90a4160cf ;;
  armv7l|armv7) bin=reality-tunnel-linux-armv7; sum=4adcbe02b58479ed0ad41f2de6c7e46fc2d827812c28c47b1f02f31f53315d7d ;;
  *) echo "Unsupported CPU" >&2; exit 1 ;;
esac
printf '%s  %s\n' "$sum" "$bin" | sha256sum -c -
if [[ ${1:-} == preview ]]; then
  chmod +x "$bin"
  exec "./$bin" preview
fi
[[ $(uname -s) == Linux && -d /run/systemd/system ]] || { echo "Requires Linux and systemd"; exit 1; }
(( EUID == 0 )) || { echo "Run as root"; exit 1; }
dir=/opt/reality-tunnel
install -d -m 755 "$dir"
tmp=$(mktemp "$dir/.new.XXXXXXXX")
trap 'rm -f -- "$tmp"' EXIT
install -m 755 "$bin" "$tmp"
printf '%s  %s\n' "$sum" "$tmp" | sha256sum -c -
mv -T -- "$tmp" "$dir/reality-tunnel"
trap - EXIT
"$dir/reality-tunnel" version
echo 'Menu: /opt/reality-tunnel/reality-tunnel menu'
exec "$dir/reality-tunnel" start
