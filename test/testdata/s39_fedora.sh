#!/bin/sh
# Preinstalled S39 direct-relay fixture only. Run as an ordinary user.
# The host shell never applies a rule. The worker inherits the SSH pipes.
set -eu
umask 077
cd "$(dirname "$0")"
if [ "${1-}" != inside ]; then
    [ "$(id -u)" -ne 0 ] && [ ! -e block ] && [ ! -e stage ] || exit 70
    HOSTNET=$(readlink /proc/self/ns/net)
    HOSTUSER=$(readlink /proc/self/ns/user)
    export HOSTNET HOSTUSER
    exec pasta -q --no-pidns --config-net -t none -u none -T none -U none -- sh ./s39.test inside "$@"
fi
shift
[ -n "$HOSTNET" ] && [ "$(readlink /proc/self/ns/net)" != "$HOSTNET" ] || exit 71
[ -n "$HOSTUSER" ] && [ "$(readlink /proc/self/ns/user)" != "$HOSTUSER" ] || exit 72
[ "$(id -u)" -eq 0 ] && [ "$(readlink /proc/self/ns/net)" != "$(readlink /proc/1/ns/net)" ] || exit 73
export XTABLES_LOCKFILE="$PWD/xtables.lock"
for cmd in iptables ip6tables; do
    "$cmd" -w 2 -nL OUTPUT >/dev/null
done
echo private > stage

gate() {
    while [ ! -e block ]; do sleep 0.1; done
    for cmd in iptables ip6tables; do
        "$cmd" -w 2 -I OUTPUT -p udp -j DROP
        "$cmd" -w 2 -I INPUT -p udp -j DROP
        "$cmd" -w 2 -C OUTPUT -p udp -j DROP
        "$cmd" -w 2 -C INPUT -p udp -j DROP
    done
    echo blocked > stage
}
gate </dev/null >/dev/null &
watch=$!
finish() {
    kill "$watch" 2>/dev/null || :
    wait "$watch" 2>/dev/null || :
}
trap finish EXIT
./s39.worker "$@"
[ "$(cat stage)" = blocked ] || exit 74
wait "$watch"
trap - EXIT
total=0
for cmd in iptables ip6tables; do
    "$cmd" -w 2 -C OUTPUT -p udp -j DROP
    "$cmd" -w 2 -C INPUT -p udp -j DROP
    rules=$("$cmd" -w 2 -nxvL OUTPUT)
    count=$(printf '%s\n' "$rules" | awk '$3=="DROP" && $4=="udp" {n+=$1} END {print n+0}')
    total=$((total + count))
done
[ "$total" -gt 0 ] || exit 75
echo "$total" > drops
echo complete > stage
