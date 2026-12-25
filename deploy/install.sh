#!/usr/bin/env bash
# Run from a private staging directory on the BT server.
set -euo pipefail
cd "$(dirname "$0")"
umask 077
host=${1:?missing domain}
[[ $EUID == 0 && $(uname -sm) == 'Linux x86_64' && $host =~ ^[a-z0-9][a-z0-9.-]+[a-z0-9]$ ]]
exec 9>/run/vgate-deploy.lock
flock -n 9 || exit 1
sha256sum -c SHA256SUMS
panel=/www/server/panel
site=$panel/vhost/nginx/$host.conf
ext=$panel/vhost/nginx/extension/$host
conf=$ext/vgate.conf
unit=/etc/systemd/system/vgate-agent.service
bt() { "$panel/pyenv/bin/python" "$PWD/bt.py" "$1" "$host" 9>&-; }
test -d "$ext" && grep -Fq "include $ext/*.conf;" "$site" || { echo 'Missing BT site extension include'; exit 1; }
nginx -t
bt check
if [[ ! -f /etc/vgate/managed ]]; then
  for path in /opt/vgate /etc/vgate /var/lib/vgate /usr/local/lib/vgate "$conf" "$unit"; do
    [[ ! -e $path ]] || { echo "Already exists: $path"; exit 1; }
  done
  if id vgate &>/dev/null || [[ -n $(ss -H -lnt sport = :8787) ]]; then echo 'User or port already in use'; exit 1; fi
  useradd --system --user-group --home-dir /var/lib/vgate --shell /usr/sbin/nologin vgate
  install -d -m 0755 /etc/vgate
  echo "$host" > /etc/vgate/managed
fi
[[ $(cat /etc/vgate/managed) == "$host" && $(id -u vgate) != 0 ]]
for path in "$unit" "$conf"; do
  [[ ! -e $path ]] || grep -qx '# managed-by-vgate' "$path" || exit 1
done
install -d -m 0755 /opt/vgate /usr/local/lib/vgate /etc/vgate/services
install -d -o vgate -g vgate -m 0700 /opt/vgate/web /var/lib/vgate
# BT recursively chowns the Go project directory. Never share an inode with root's agent.
install -m 0755 vgate /usr/local/lib/vgate/engine.next
# Retire the legacy child before the new agent replaces its network cleanup hook.
legacy=vgate-openvpn-tcp.service
child=/etc/systemd/system/$legacy
marker=/etc/vgate/openvpn-tcp-1195
if [[ -e $child || -L $child ]]; then
  [[ -f /etc/vgate/services/openvpn/.vgate && -f $child && ! -L $child ]] &&
    grep -Fxq '# managed-by-vgate' "$child" &&
    grep -Fxq 'ExecStopPost=+/etc/vgate/services/network openvpn-tcp down' "$child" || {
      echo 'Refusing to remove unrecognized OpenVPN service'; exit 1
    }
  systemctl disable --now "$legacy"
  if [[ -f /run/vgate-openvpn-tcp.wan ]]; then /etc/vgate/services/network openvpn-tcp down; fi
  rules=$(iptables-save)
  if [[ $rules == *vgate-openvpn-tcp* ]] || systemctl is-active --quiet "$legacy"; then
    echo 'Legacy OpenVPN cleanup incomplete'; exit 1
  fi
  unlink "$child"
  systemctl daemon-reload
fi
if [[ -f /etc/vgate/services/openvpn/.vgate && -f $marker && ! -L $marker && ! -s $marker ]]; then
  unlink "$marker"
fi
# Upgrade existing managed services before replacing the working binaries.
/usr/local/lib/vgate/engine.next upgrade-services
mv -Tf /usr/local/lib/vgate/engine.next /usr/local/lib/vgate/engine
install -o vgate -g vgate -m 0750 vgate /opt/vgate/web.next
mv -Tf /opt/vgate/web.next /opt/vgate/web/vgate
install -m 0644 vgate-agent.service "$unit"
systemctl daemon-reload
systemctl enable vgate-agent.service
systemctl restart vgate-agent.service
bt deploy
systemctl is-active --quiet vgate-agent.service
test -S /run/vgate/agent.sock
curl --retry 5 --retry-connrefused --retry-delay 1 -fsS http://127.0.0.1:8787/ >/dev/null
[[ $(curl -sS -o /dev/null -w '%{http_code}' http://127.0.0.1:8787/api/overview) == 401 ]]
if [[ -f $conf ]]; then cp -p "$conf" previous.conf; fi
install -m 0644 vgate.conf "$conf"
check_site() {
  for attempt in 1 2 3 4 5; do
    if curl --max-time 8 --resolve "$host:443:127.0.0.1" -fs "https://$host/" | grep -q 'id="root"'; then return 0; fi
    sleep 1
  done
  return 1
}
if ! nginx -t || ! nginx -s reload || ! check_site; then
  if [[ -f previous.conf ]]; then cp -p previous.conf "$conf"; else unlink "$conf"; fi
  nginx -t && nginx -s reload
  echo 'Site check failed; restored previous Nginx extension'; exit 1
fi
echo "vgate ready: https://$host/"
