#!/usr/bin/env bash
set -euo pipefail

case "$(uname -m)" in
  x86_64|amd64) bin=reality-tunnel-linux-amd64; sum=e62f8f0f3339370aaf0d95f4f38c4c5fc753a65ec19922f8c1e3c2261d811cbd ;;
  aarch64|arm64) bin=reality-tunnel-linux-arm64; sum=9f43a94bf89a35c20fc72bf7b4c8b08e5f6b203ae69de9e55ea3cc5bfb8061b5 ;;
  armv7l|armv7) bin=reality-tunnel-linux-armv7; sum=7f2dec1b60b616491d7403a4cdc90697786744aaf50e1fc552eff87134af8d58 ;;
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
