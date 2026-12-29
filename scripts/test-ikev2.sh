#!/bin/bash
# Linux: run with unshare -mn, extracted Ubuntu packages in root/ and generated fixtures.
set -euo pipefail
[[ $(stat -Lc%i /proc/1/ns/net) != $(stat -Lc%i /proc/self/ns/net) && $(stat -Lc%i /proc/1/ns/mnt) != $(stat -Lc%i /proc/self/ns/mnt) ]]
mount --make-rprivate /
mount -t overlay -o lowerdir="$PWD/root/usr/lib:/usr/lib" overlay /usr/lib
mount -t tmpfs tmpfs /run
export LD_LIBRARY_PATH=/usr/lib/ipsec
mount -t overlay -o lowerdir="$PWD/root/etc:/etc" overlay /etc
mount --bind "$PWD/strongswan.conf" /etc/strongswan.conf
mount --bind "$PWD/entries" /etc/swanctl/swanctl.conf
ctl=$PWD/root/usr/sbin/swanctl
ip link set lo up
unshare -mn sh -ec 'mount -t tmpfs tmpfs /run; exec sleep 65' & pid=$!
trap 'kill "$pid" ${server:-} ${client:-} 2>/dev/null || :' EXIT
sleep .2
cl(){ nsenter -t "$pid" -m -n -- "$@"; }
ip link add name server0 type veth peer name client0
ip link set client0 netns "$pid"
ip addr add 192.0.2.1/24 dev server0; ip link set server0 up
cl ip link set lo up;cl ip addr add 192.0.2.2/24 dev client0;cl ip link set client0 up
ip route add default via 192.0.2.2 dev server0
iptables -P FORWARD DROP
bash network.sh ikev2 up
/usr/lib/ipsec/charon >server.log 2>&1 & server=$!
nsenter -t "$pid" -m -n -- /usr/lib/ipsec/charon >client.log 2>&1 & client=$!
sleep .6
"$ctl" --load-all --noprompt
cl "$ctl" --load-all --file "$PWD/client.conf"
timeout 10 nsenter -t "$pid" -m -n -- "$ctl" --initiate --child tunnel
"$ctl" --list-sas --raw | grep -q 'remote-id=vg-557365722d3031.invalid.*state=INSTALLED'
cl "$ctl" --terminate --ike vgate
"$ctl" --load-all --clear --file "$PWD/revoked"
if timeout 10 nsenter -t "$pid" -m -n -- "$ctl" --initiate --child tunnel >revoked.log 2>&1; then exit 1; fi
grep -q AUTHENTICATION_FAILED revoked.log
"$ctl" --load-all --clear --file "$PWD/empty"
[[ -z $("$ctl" --list-conns) ]]
bash network.sh ikev2 down
[[ $(iptables-save) != *vgate-ikev2* ]]
echo 'IKEv2 OK: multi-user, SA, revocation, empty, network cleanup'
