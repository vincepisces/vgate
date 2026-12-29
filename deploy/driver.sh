#!/bin/bash
set -euo pipefail
umask 077
id=$1; action=$2
xray=0; sing=0
case "$id" in wireguard|openvpn|mtproxy|ikev2) ;; vless|vmess|trojan) xray=1;; ss|ss2022|hysteria2|tuic|anytls|socks5|http|https) sing=1;; *) exit 2;; esac
base=/etc/vgate/services; dir="$base/$id"; unit="vgate-$id.service"; file="/etc/systemd/system/$unit"
export DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=l
healthy(){
 systemctl is-active --quiet "$unit" || return 1
 if (( xray )); then [[ -S /run/vgate-$id/ws.sock && -S /run/vgate-$id/stats.sock ]]; fi
}
# Generate once. Never silently replace a key already referenced by clients.
openvpn_material(){
 local mode=$1 tmp f
 for f in tc.key dh.pem; do
  [[ ! -L $f && ( ! -e $f || ( -f $f && -O $f ) ) ]] || return 1
 done
 if [[ $mode == create ]]; then
  if [[ ! -e tc.key ]]; then
   tmp=$(mktemp .tc.XXXXXXXX)
   openvpn --genkey secret "$tmp"
   mv "$tmp" tc.key
  fi
  if [[ ! -e dh.pem ]]; then
   tmp=$(mktemp .dh.XXXXXXXX)
   openssl genpkey -genparam -algorithm DH -pkeyopt group:ffdhe3072 -out "$tmp"
   mv "$tmp" dh.pem
  fi
 fi
 chmod 600 tc.key dh.pem
 awk '/^#/ && !state {next}
      /^-----BEGIN OpenVPN Static key V1-----$/ && !state {state=1; next}
      /^[0-9a-fA-F]+$/ && length==32 && state==1 {n++; next}
      /^-----END OpenVPN Static key V1-----$/ && state==1 {state=2; next}
      {bad=1} END {exit (bad || state!=2 || n!=16)}' tc.key
 openssl dhparam -in dh.pem -check -noout
}
# Stage stats for the next service start. Deploys must not drop active tunnels.
openvpn_status(){
 local conf=$1 tmp
 if grep -Eq '^[[:space:]]*status(-version)?[[:space:]]' "$conf"; then return; fi
 tmp=$(mktemp .status.XXXXXXXX)
 cat "$conf" > "$tmp"
 printf '\nstatus /run/vgate-openvpn.status 5\nstatus-version 3\n' >> "$tmp"
 mv -T "$tmp" "$conf"
}
proxy_metrics(){
 # Do not break an older installation if another service owns this port.
 if [[ -f config.py ]] && ! grep -qx 'METRICS_PORT=18787' config.py && [[ -n $(ss -Hlnt 'sport = :18787') ]]; then return 0; fi
 cat <<'PYCONFIG'
METRICS_PORT=18787
METRICS_LISTEN_ADDR_IPV4="127.0.0.1"
METRICS_LISTEN_ADDR_IPV6=False
METRICS_WHITELIST=["127.0.0.1"]
METRICS_EXPORT_LINKS=False
PYCONFIG
}
upgrade_proxy_metrics(){
 local proxy="$dir" tmp
 [[ -f $proxy/installed && -f $proxy/.vgate && ! -L $proxy && -f $proxy/config.py && ! -L $proxy/config.py ]] || return 0
 grep -Fxq '# managed-by-vgate' "$file"
 if grep -q 'METRICS_PORT' "$proxy/config.py" || [[ -n $(ss -Hlnt 'sport = :18787') ]]; then return; fi
 tmp=$(mktemp "$proxy/.metrics.XXXXXXXX")
 cat "$proxy/config.py" > "$tmp"
 proxy_metrics >> "$tmp"
 chgrp vgate-mtp "$tmp"; chmod 640 "$tmp"; mv -T "$tmp" "$proxy/config.py"
}
upgrade_openvpn(){
 [[ -f $dir/installed ]] || return 0
 [[ -f $dir/.vgate && ! -L $dir && -f $file && ! -L $file ]]
 grep -Fxq '# managed-by-vgate' "$file"
 grep -Fxq "ExecStartPre=+$base/network openvpn up" "$file"
 cd "$dir"
 [[ -f server.conf && ! -L server.conf && -x $base/network && ! -L $base/network ]]
 grep -Fxq 'proto udp4' server.conf
 grep -Fxq 'port 1194' server.conf
 # Refuse a partial or custom migration instead of overriding manual settings.
 local settings
 running=0
 settings=$(grep -E '^[[:space:]]*(dh|auth|tls-auth|tls-crypt|tls-crypt-v2|key-direction)[[:space:]]' server.conf)
 if [[ $settings == "dh $dir/dh.pem"$'\n'"tls-crypt $dir/tc.key"$'\n'"auth SHA512" ]]; then
  openvpn_material check
  openvpn_status server.conf
  return
 fi
 [[ $settings == 'dh none' ]] || { echo 'Unexpected OpenVPN TLS settings'; exit 1; }
 openvpn_material create
 if healthy; then running=1; else [[ $(systemctl show -p ActiveState --value "$unit") == inactive ]]; fi
 # The embedded network hook accepts both the old and new saved WAN formats.
 backup=$(mktemp -d "$dir/pre-tls.XXXXXXXX")
 cp -p server.conf "$base/network" "$backup/"
 sed "s|^dh none$|dh $dir/dh.pem\\ntls-crypt $dir/tc.key\\nauth SHA512|" server.conf > "$backup/new.conf"
 openvpn_status "$backup/new.conf"
 cat > "$backup/new.network"
 test -s "$backup/new.network"
 bash -n "$backup/new.network"
 chmod 755 "$backup/new.network"
 rollback_tls(){
  echo 'OpenVPN migration failed; restoring configuration and network hook' >&2
  if (( running )); then systemctl stop "$unit" || :; fi
  cp -p "$backup/server.conf" server.conf
  cp -p "$backup/network" "$base/network"
  if (( running )); then systemctl start "$unit"; fi
 }
 trap rollback_tls EXIT
 mv -T "$backup/new.network" "$base/network"
 mv -T "$backup/new.conf" server.conf
 if (( running )); then
  systemctl restart "$unit"
  sleep 2
  healthy
  [[ -n $(ss -Hlnu 'sport = :1194') ]]
  read -r wan src < /run/vgate-openvpn.wan
  iptables -w -t nat -C POSTROUTING -o "$wan" -s 10.92.0.0/24 -j SNAT --to-source "$src" -m comment --comment vgate-openvpn
 fi
 trap - EXIT
 echo "OpenVPN upgraded; re-export all client profiles. Backup: $backup"
}
sync_files(){
 case "$id" in
 wireguard)
  { printf '[Interface]\nPrivateKey = %s\nListenPort = 51820\nAddress = 10.91.0.1/24\n' "$(cat private)"; if grep -q '^# rate ' entries; then echo "PostUp = $base/rates"; fi; cat entries; } > next
  mv next vgwg0.conf
  if systemctl is-active --quiet "$unit"; then wg syncconf vgwg0 <(wg-quick strip "$dir/vgwg0.conf"); "$base/rates"; fi;;
 openvpn)
  # Upgrade existing installations only when the first active cert is added.
  local migrated=0
  if grep -q ' cert:' entries && ! grep -qx 'verify-client-cert optional' server.conf; then
    grep -qx 'verify-client-cert none' server.conf && grep -qx 'username-as-common-name' server.conf || return 1
    cp -p server.conf server.conf.pre-certificate
    sed -e 's/^verify-client-cert none$/verify-client-cert optional/' \
        -e 's/^username-as-common-name$/auth-user-pass-optional/' server.conf >server.conf.next
    mv server.conf.next server.conf
    migrated=1
  fi
  install -m 0640 -g vgate-vpn entries users.new; mv users.new users
  if systemctl is-active --quiet "$unit"; then
    if ! systemctl restart "$unit" || ! sleep 1 || ! healthy; then
      if (( migrated )); then cp -p server.conf.pre-certificate server.conf; fi
      return 1
    fi
  fi;;
 ikev2|vless|vmess|trojan|ss|ss2022|hysteria2|tuic|anytls|socks5|http|https)
  # systemd reads the root-only entries file afresh on each start.
  if systemctl is-active --quiet "$unit"; then
    # Frequent account edits must not exhaust systemd's start limit.
    systemctl reset-failed "$unit"
    systemctl restart "$unit"; sleep 1; healthy
  fi;;
 mtproxy)
  { echo 'USERS = {'; cat entries; echo '}'; echo 'PORT=8443'; echo 'MODES={"secure":True}'; echo 'MASK=False'; echo 'LISTEN_ADDR_IPV6=False'; proxy_metrics; } > next
  chgrp vgate-mtp next; chmod 640 next; mv next config.py
  if systemctl is-active --quiet "$unit"; then systemctl restart "$unit"; fi;;
 esac
}
case "$action" in
 upgrade)
  exec 8>/run/vgate-install.lock; flock 8
  case "$id" in openvpn) upgrade_openvpn;; mtproxy) upgrade_proxy_metrics;; *) exit 2;; esac
  exit;;
 start) systemctl enable --now "$unit"; if [[ $id == openvpn || $id == ikev2 || $xray == 1 || $sing == 1 ]]; then sleep 1; healthy; fi; exit;;
 stop) systemctl disable --now "$unit"; exit;;
 restart) systemctl enable "$unit"; systemctl restart "$unit"; if [[ $id == openvpn || $id == ikev2 || $xray == 1 || $sing == 1 ]]; then sleep 1; healthy; fi; exit;;
 remove)
  systemctl disable --now "$unit"
  unlink "$file"; systemctl daemon-reload; mv "$dir" "$dir.removed.$(date +%s%N)"; exit;;
 sync) cd "$dir"; sync_files; exit;;
 install) ;;
 *) exit 2;;
esac
exec 8>/run/vgate-install.lock; flock 8
if [[ -e $file ]] && ! grep -q '^# managed-by-vgate$' "$file"; then echo 'Existing service conflict'; exit 1; fi
if [[ -d $dir ]]; then
  [[ ! -e $dir/installed && -e $dir/.vgate ]] || { echo 'Existing configuration conflict'; exit 1; }
  if [[ -e $file ]]; then systemctl disable --now "$unit"; fi
  mv "$dir" "$dir.failed.$(date +%s%N)"
fi
install -d -m 0755 "$dir"; cd "$dir"; touch .vgate
case "$id" in
 ikev2)
  if [[ -f $base/.ike-defaults ]]; then sha256sum --check --status "$base/.ike-defaults"; else [[ ! -e /etc/strongswan.conf && ! -e /etc/swanctl ]]; fi
  [[ ! -e /run/charon.pid && ! -e /run/charon.vici && ! -e /etc/ipsec.conf ]] || { echo 'Existing IPsec configuration'; exit 1; }
  [[ -z $(ip xfrm policy) ]]
  [[ -z $(ip xfrm state) ]] || exit 1
  pkgs=(strongswan-charon strongswan-swanctl libstrongswan-standard-plugins); subnet=10.93.0.0/24
  cat >entries; test -s entries;;
 wireguard) pkgs=(wireguard-tools); ! ip link show vgwg0 2>/dev/null || exit 1; subnet=10.91.0.0/24;;
 openvpn) pkgs=(openvpn openssl); test -c /dev/net/tun; ! ip link show tunvg0 2>/dev/null || exit 1; subnet=10.92.0.0/24;;
 ss|ss2022|hysteria2|tuic|anytls|socks5|http|https)
  pkgs=(curl ca-certificates)
  IFS= read -r server; IFS= read -r controller
  printf '%s\n' "$server" >public; printf '%s\n' "$controller" >controller
  cat >entries; test -s entries;;
 vless|vmess|trojan) pkgs=(curl ca-certificates unzip); cat >entries; test -s entries;;
 mtproxy) [[ -z $(ss -Hlnt 'sport = :18787') ]] || { echo "MTProxy local metrics port in use"; exit 1; }; pkgs=(python3 python3-cryptography curl ca-certificates);;
esac
if [[ -n ${subnet:-} && -n $(ip -4 route show match "$subnet" | grep -v '^default' || true) ]]; then echo 'Subnet conflict'; exit 1; fi
apt-get -o DPkg::Lock::Timeout=60 update -q </dev/null
if (( ! xray )); then pkgs+=(iptables); fi
apt-get -o DPkg::Lock::Timeout=60 install --no-install-recommends -y "${pkgs[@]}" </dev/null
cat > service.tmp <<UNIT
# managed-by-vgate
[Unit]
Description=vgate $id
After=network-online.target ufw.service
Wants=network-online.target
[Install]
WantedBy=multi-user.target
[Service]
WorkingDirectory=$dir
UMask=0077
UNIT
if (( ! xray )); then
 cat >>service.tmp <<UNIT
ExecStartPre=+$base/network $id up
ExecStopPost=+$base/network $id down
UNIT
fi
case "$id" in
ikev2)
 sha256sum /etc/strongswan.conf /etc/swanctl/swanctl.conf >"$base/.ike-defaults"
 # No distro starter is installed. Never load credentials into another daemon.
 cat >strongswan.conf <<'SWAN'
charon {
 load = random nonce aes sha2 sha1 kdf hmac gcm openssl kernel-netlink socket-default vici attr
 install_routes = no
}
swanctl {
 load = random nonce aes sha2 sha1 kdf hmac openssl pem pkcs1 pkcs8 x509
}
SWAN
 cat >load <<'LOAD'
#!/bin/bash
set -eu
for i in {1..50}; do
 if [[ -S /run/charon.vici ]]; then
  exec /usr/sbin/swanctl --load-all --noprompt
 fi
 sleep .1
done
exit 1
LOAD
 chmod 700 load
 cat >>service.tmp <<UNIT
BindReadOnlyPaths=$dir/strongswan.conf:/etc/strongswan.conf
BindReadOnlyPaths=$dir/entries:/etc/swanctl/swanctl.conf
ExecStartPre=/usr/bin/test ! -e /run/charon.vici
ExecStartPre=/usr/bin/test ! -e /run/charon.pid
ExecStart=/usr/lib/ipsec/charon
ExecStartPost=$dir/load
Restart=on-failure
RestartSec=5
PrivateTmp=yes
UNIT
 ;;
wireguard)
 wg genkey > private; wg pubkey <private >public
 cat >>service.tmp <<UNIT
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/bin/wg-quick up $dir/vgwg0.conf
ExecStop=/usr/bin/wg-quick down $dir/vgwg0.conf
UNIT
 ;;
openvpn)
 getent passwd vgate-vpn >/dev/null || useradd -r -U -s /usr/sbin/nologin vgate-vpn
 openssl req -new -newkey rsa:3072 -nodes -x509 -days 3650 -subj /CN=vgate-CA -keyout ca.key -out public -addext basicConstraints=critical,CA:TRUE
 openssl req -new -newkey rsa:3072 -nodes -subj /CN=vgate -keyout server.key -out server.csr
 printf 'extendedKeyUsage=serverAuth\nkeyUsage=digitalSignature,keyEncipherment\n' > ext
 openssl x509 -req -in server.csr -CA public -CAkey ca.key -CAcreateserial -days 1825 -extfile ext -out server.crt
 openvpn_material create
 cat >server.conf <<CONF
port 1194
proto udp4
dev tunvg0
dev-type tun
topology subnet
server 10.92.0.0 255.255.255.0
push "redirect-gateway def1 bypass-dhcp"
push "dhcp-option DNS 8.8.8.8"
ca $dir/public
cert $dir/server.crt
key $dir/server.key
dh $dir/dh.pem
tls-crypt $dir/tc.key
auth SHA512
tls-version-min 1.2
verify-client-cert optional
auth-user-pass-optional
script-security 2
tmp-dir /tmp
auth-user-pass-verify "/usr/local/lib/vgate/engine verify" via-file
keepalive 10 90
persist-key
persist-tun
user vgate-vpn
group vgate-vpn
verb 3
CONF
 openvpn_status server.conf
 cat >>service.tmp <<UNIT
ExecStart=/usr/sbin/openvpn --config $dir/server.conf
Restart=on-failure
RestartSec=5
PrivateTmp=true
UNIT
 ;;
vless|vmess|trojan)
 curl --proto '=https' --proto-redir '=https' --max-time 120 --retry 2 -fsSL https://github.com/XTLS/Xray-core/releases/download/v26.12.22/Xray-linux-64.zip -o xray.zip
 echo '70d9c5eaee8950b117c1a00ee118ae1e65d3bfd4217c7447a4b37b0cb9d7d34e  xray.zip' | sha256sum -c -
 unzip -p xray.zip xray > xray; chmod 755 xray; rm xray.zip
 cat >>service.tmp <<UNIT
DynamicUser=yes
RuntimeDirectory=vgate-$id
RuntimeDirectoryMode=0755
LoadCredential=config.json:$dir/entries
ExecStartPre=$dir/xray run -test -config %d/config.json
ExecStart=$dir/xray run -config %d/config.json
Restart=on-failure
RestartSec=5
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
UNIT
 ;;
ss|ss2022|hysteria2|tuic|anytls|socks5|http|https)
 curl --proto '=https' --proto-redir '=https' --max-time 180 --retry 1 -fsSL https://github.com/SagerNet/sing-box/releases/download/v1.14.12/sing-box-1.14.12-linux-amd64.tar.gz -o sb.tgz
 echo '46c37c49897680f296d2af2b142ddc02fce6f9db139ffbf51b61389f6c22be2a  sb.tgz' | sha256sum -c -
 tar -xzf sb.tgz --strip-components=1 sing-box-1.14.12-linux-amd64/sing-box
 chmod 755 sing-box; rm sb.tgz
 case "$id" in
  hysteria2|tuic|anytls|https)
   host=$(cat /etc/vgate/managed)
   [[ $host =~ ^[a-z0-9][a-z0-9.-]+[a-z0-9]$ ]]
   cert=/www/server/panel/vhost/cert/$host
   test -s "$cert/fullchain.pem"; test -s "$cert/privkey.pem"
   printf 'LoadCredential=cert.pem:%s/fullchain.pem\nLoadCredential=key.pem:%s/privkey.pem\n' "$cert" "$cert" >>service.tmp;;
 esac
 cat >>service.tmp <<UNIT
DynamicUser=yes
LoadCredential=config.json:$dir/entries
ExecStartPre=$dir/sing-box check -c %d/config.json
ExecStart=$dir/sing-box run -c %d/config.json
Restart=on-failure
RestartSec=5
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
StandardOutput=null
StandardError=null
UNIT
 ;;
mtproxy)
 getent passwd vgate-mtp >/dev/null || useradd -r -U -s /usr/sbin/nologin vgate-mtp
 curl --max-time 60 --retry 2 -fsSL https://raw.githubusercontent.com/alexbers/mtprotoproxy/bd5b03cd998eee5e916c5fcea8519d6d2c331d4d/mtprotoproxy.py -o proxy.py
 echo '9ad37e6f86430eb973327d64605d6739890b4a4e2891fa72bc2f2ffb35d62e2d  proxy.py' | sha256sum -c -
 chmod 644 proxy.py
 cat >>service.tmp <<UNIT
User=vgate-mtp
Group=vgate-mtp
ExecStart=/usr/bin/python3 -I $dir/proxy.py $dir/config.py
StandardOutput=null
Restart=on-failure
RestartSec=5
NoNewPrivileges=yes
UNIT
 ;;
esac
if [[ $id != ikev2 ]] && (( ! xray && ! sing )); then : >entries; fi
echo '[]' >peers.json; sync_files
install -m 0644 service.tmp "$file"; systemctl daemon-reload
if ! systemctl enable --now "$unit" || ! sleep 2 || ! healthy; then
 systemctl disable --now "$unit"; exit 1
fi
touch installed
