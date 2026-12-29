#!/bin/bash
# Called from wg-quick PostUp and after live sync. Own only the recorded flower handles.
set -euo pipefail
umask 077
cd /etc/vgate/services/wireguard
exec 8>/run/vgate-rates.lock; flock 8
state=/run/vgate-wireguard.rates
if [[ ! -s $state ]] && ! grep -q '^# rate ' entries; then exit 0; fi
if ! tc qdisc show dev vgwg0 | grep -q 'qdisc clsact '; then
 tc qdisc add dev vgwg0 clsact
fi
if [[ -s $state ]]; then
 while read -r direction pref; do
  args=(dev vgwg0 "$direction" protocol ip pref "$pref")
  filters=$(tc filter show "${args[@]}")
  if [[ $filters == *'handle 0x7667 '* || $filters == *'handle 0x7667'$'\n'* ]]; then
   tc filter del "${args[@]}" handle 0x7667 flower
  fi
 done < "$state"
fi
: > "$state"
limit(){
 local direction=$1 match=$2 rate=$3 pref=$((20000+slot)) burst
 (( rate > 0 )) || return 0
 burst=$((64+rate*2))
 local args=(dev vgwg0 "$direction" protocol ip pref "$pref")
 filters=$(tc filter show "${args[@]}")
 [[ -z $filters ]] || { echo "tc priority $pref already in use" >&2; exit 1; }
 tc filter add "${args[@]}" handle 0x7667 flower "$match" "10.91.0.$slot/32" action police rate "${rate}mbit" burst "${burst}k" mtu 65535 conform-exceed drop/pipe
 printf '%s %d\n' "$direction" "$pref" >> "$state"
}
while read -r marker kind slot up down rest; do
 [[ $marker == '#' && $kind == rate ]] || continue
 [[ $slot =~ ^[0-9]+$ && $up =~ ^[0-9]+$ && $down =~ ^[0-9]+$ && -z $rest ]]
 (( slot >= 2 && slot <= 254 && up <= 10000 && down <= 10000 ))
 limit ingress src_ip "$up"
 limit egress dst_ip "$down"
done <entries
