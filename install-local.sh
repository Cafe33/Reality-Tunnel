#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "$0")"
case "$(uname -m)" in
  x86_64|amd64) bin=reality-tunnel-linux-amd64; sum=e62f8f0f3339370aaf0d95f4f38c4c5fc753a65ec19922f8c1e3c2261d811cbd ;;
  aarch64|arm64) bin=reality-tunnel-linux-arm64; sum=9f43a94bf89a35c20fc72bf7b4c8b08e5f6b203ae69de9e55ea3cc5bfb8061b5 ;;
  armv7l|armv7) bin=reality-tunnel-linux-armv7; sum=7f2dec1b60b616491d7403a4cdc90697786744aaf50e1fc552eff87134af8d58 ;;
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
