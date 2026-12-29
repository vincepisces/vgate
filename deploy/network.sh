#!/bin/bash
# Only rules tagged for this service are added/removed. Never flush host chains.
set -euo pipefail
id=$1; op=$2
case "$id" in
 ikev2) port=500; net=10.93.0.0/24;;
 wireguard) port=51820; dev=vgwg0; net=10.91.0.0/24;;
 openvpn) port=1194; dev=tunvg0; net=10.92.0.0/24;;
 mtproxy) port=8443;;
 ss) port=8388;;
 ss2022) port=8389;;
 hysteria2) port=8444;;
 tuic) port=8445;;
 anytls) port=8446;;
 https) port=8447;;
 socks5|http) exit 0;;
 *) exit 2;;
esac
exec 9>/run/vgate-network.lock; flock 9
[[ $op == up || $op == down ]] || exit 2
rule(){
 local table=$1 chain=$2; shift 2
 local args=("$@" -m comment --comment "vgate-$id")
 if iptables -w -t "$table" -C "$chain" "${args[@]}" 2>/dev/null; then
  if [[ $op == down ]]; then iptables -w -t "$table" -D "$chain" "${args[@]}"; fi
 elif [[ $op == up ]]; then iptables -w -t "$table" -I "$chain" 1 "${args[@]}"; fi
}
if [[ $id == openvpn ]]; then rm -f /run/vgate-openvpn.status; fi
case "$id" in
 mtproxy|anytls|https) rule filter INPUT -p tcp --dport "$port" -j ACCEPT; exit;;
 hysteria2|tuic) rule filter INPUT -p udp --dport "$port" -j ACCEPT; exit;;
 ss|ss2022) rule filter INPUT -p tcp --dport "$port" -j ACCEPT; rule filter INPUT -p udp --dport "$port" -j ACCEPT; exit;;
esac
wanfile=/run/vgate-"$id".wan
if [[ $op == up ]]; then
 if [[ $id == openvpn ]]; then
  # Ask the kernel for the actual egress interface and locally assigned source.
  route=$(ip -4 route get 8.8.8.8)
  read -r wan src < <(awk 'NR==1 {for(i=1;i<NF;i++) {if($i=="dev") d=$(i+1); if($i=="src") s=$(i+1)} print d,s}' <<< "$route")
  [[ -n $wan && $wan != lo && $wan != "$dev" && $src =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ ]]
  ip -4 -o addr show dev "$wan" | awk -v src="$src" 'split($4,a,"/") && a[1]==src {found=1} END {exit !found}'
  printf '%s %s\n' "$wan" "$src" > "$wanfile"
 else
  ip -4 route show default | awk 'NR==1 {print $5}' > "$wanfile"
 fi
 if [[ $(cat /proc/sys/net/ipv4/ip_forward) == 0 ]] && ! iptables -S FORWARD | grep '^-P FORWARD DROP' >/dev/null; then
  echo 'Refusing to enable forwarding with permissive host policy' >&2; exit 1
 fi
fi
[[ $op != down || -f $wanfile ]] || exit 0
read -r wan src < "$wanfile"; test -n "$wan"
rule filter INPUT -p udp --dport "$port" -j ACCEPT
if [[ $id == ikev2 ]]; then
 rule filter INPUT -p udp --dport 4500 -j ACCEPT
 rule filter INPUT -s "$net" -m policy --dir in --pol ipsec -j DROP
 rule filter FORWARD -s "$net" -j DROP
 rule filter FORWARD -d "$net" -j DROP
 rule filter FORWARD -s "$net" -o "$wan" -m policy --dir in --pol ipsec -j ACCEPT
 for blocked in 0.0.0.0/8 10.0.0.0/8 100.64.0.0/10 127.0.0.0/8 169.254.0.0/16 172.16.0.0/12 192.168.0.0/16 224.0.0.0/3; do
  rule filter FORWARD -s "$net" -d "$blocked" -j DROP
 done
 rule filter FORWARD -i "$wan" -d "$net" -m conntrack --ctstate ESTABLISHED,RELATED -m policy --dir out --pol ipsec -j ACCEPT
else
rule filter INPUT -i "$dev" -j DROP
rule filter FORWARD -i "$dev" -j DROP
rule filter FORWARD -i "$dev" -s "$net" -o "$wan" -j ACCEPT
for blocked in 0.0.0.0/8 10.0.0.0/8 100.64.0.0/10 127.0.0.0/8 169.254.0.0/16 172.16.0.0/12 192.168.0.0/16 224.0.0.0/4; do
 rule filter FORWARD -i "$dev" -d "$blocked" -j DROP
done
rule filter FORWARD -i "$wan" -o "$dev" -d "$net" -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT
fi
if [[ $id == openvpn && -n $src ]]; then
 rule nat POSTROUTING -o "$wan" -s "$net" -j SNAT --to-source "$src"
else
 # WireGuard, or the first stop of an older OpenVPN installation.
 rule nat POSTROUTING -o "$wan" -s "$net" -j MASQUERADE
fi
if [[ $op == up ]]; then
 if [[ $(cat /proc/sys/net/ipv4/ip_forward) == 0 ]]; then touch /run/vgate-forward-owned; sysctl -q -w net.ipv4.ip_forward=1; fi
else
 unlink "$wanfile"
 if [[ -f /run/vgate-forward-owned && ! -e /run/vgate-wireguard.wan && ! -e /run/vgate-openvpn.wan && ! -e /run/vgate-ikev2.wan ]]; then sysctl -q -w net.ipv4.ip_forward=0; unlink /run/vgate-forward-owned; fi
fi
