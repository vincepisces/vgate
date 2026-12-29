#!/bin/bash
# Run via unshare -mn from a scratch directory containing rates.sh.
set -euo pipefail
[[ $(stat -Lc%i /proc/1/ns/net) != $(stat -Lc%i /proc/self/ns/net) && $(stat -Lc%i /proc/1/ns/mnt) != $(stat -Lc%i /proc/self/ns/mnt) ]]
mount --make-rprivate /
mount -t tmpfs tmpfs /run
mount -t tmpfs tmpfs /etc/vgate
mkdir -p /etc/vgate/services/wireguard
entries=/etc/vgate/services/wireguard/entries
ip link add vgwg0 type wireguard
ip link set vgwg0 up
tc qdisc add dev vgwg0 clsact
tc filter add dev vgwg0 ingress protocol ip pref 100 flower src_ip 192.0.2.1 action pass
echo '# rate 2 10 25' > "$entries"
bash rates.sh
tc filter show dev vgwg0 ingress | grep -q 'rate 10Mbit'
tc filter show dev vgwg0 egress | grep -q 'rate 25Mbit'
echo '# rate 2 0 5' > "$entries"
bash rates.sh
[[ -z $(tc filter show dev vgwg0 ingress pref 20002) ]]
tc filter show dev vgwg0 egress | grep -q 'rate 5Mbit'
: > "$entries"; bash rates.sh
[[ -z $(tc filter show dev vgwg0 egress) ]]
tc filter show dev vgwg0 ingress | grep -q '192.0.2.1'
echo 'WireGuard OK: ingress, egress, edit, remove, preserve unrelated filters'
