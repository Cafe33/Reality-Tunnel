#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "$0")"
case "$(uname -m)" in
  x86_64|amd64) bin=reality-tunnel-linux-amd64; sum=f7547b90840f850dc5c076f8c75d16c110d0fc461b8f7c6ff0b3ecaf7cda7932 ;;
  aarch64|arm64) bin=reality-tunnel-linux-arm64; sum=c2dc20fec59231ae98e4ab081cdb38f7f727d614914c241c02bdc21be8d321d4 ;;
  armv7l|armv7) bin=reality-tunnel-linux-armv7; sum=b690b6fe25df2dfbfca256b13ea92029541eec2b1eaa80d60d75ebee4d0065da ;;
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
exec "$dir/reality-tunnel" menu
