#!/usr/bin/env bash
# Copyright 2026 Contextual, Inc. https://agentrq.com
# This notice may not be modified or removed.
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
#
# The encrypted volume of an agentrq-rp-pro host (deploy/README.md, "The
# encrypted volume"), as setup.sh made it and /etc/agentrq-rp-pro/volume.conf
# describes it. Installed as /usr/local/sbin/agentrq-rp-pro-volume; the
# agentrq-rp-pro-volume unit runs open at boot and close at shutdown.
#
#   agentrq-rp-pro-volume open             unlock (TPM2 or keyfile, never a
#                                          prompt), check, mount, and bind
#                                          Docker's state onto it
#   agentrq-rp-pro-volume close            the reverse; Docker must be stopped
#   agentrq-rp-pro-volume status
#   agentrq-rp-pro-volume check-bind DIR   whether /var/lib/DIR is the
#                                          volume's (Docker's units ask it)

set -euo pipefail

CONF=${AGENTRQ_RP_PRO_VOLUME_CONF:-/etc/agentrq-rp-pro/volume.conf}

die() {
	printf 'volume: %s\n' "$*" >&2
	exit 1
}
say() { printf 'volume: %s\n' "$*" >&2; }

[ -r "$CONF" ] || die "$CONF is missing: setup.sh writes it"
SOURCE="" MAPPER="" MOUNT="" UNLOCK="" KEYFILE="" STATE_DIRS=""
while IFS='=' read -r k v; do
	case $k in
	SOURCE | MAPPER | MOUNT | UNLOCK | KEYFILE | STATE_DIRS) printf -v "$k" '%s' "$v" ;;
	esac
done <"$CONF"
[ -n "$SOURCE" ] && [ -n "$MAPPER" ] && [ -n "$MOUNT" ] && [ -n "$UNLOCK" ] || die "$CONF is incomplete"

# libdevmapper makes the /dev/mapper node itself when no udev can: none
# runs, or this is a container, whose udev hears no kernel events.
no_udev() {
	if systemd-detect-virt -c -q 2>/dev/null || ! pgrep -x systemd-udevd >/dev/null; then
		export DM_DISABLE_UDEV=1
	fi
}
is_open() {
	dmsetup info "$MAPPER" >/dev/null 2>&1 || return 1
	[ -e "/dev/mapper/$MAPPER" ] || dmsetup mknodes "$MAPPER"
}
is_mounted() { findmnt -rn -S "/dev/mapper/$MAPPER" -T "$MOUNT" >/dev/null 2>&1; }
same() { [ "$(stat -c %d:%i "$1" 2>/dev/null)" = "$(stat -c %d:%i "$2" 2>/dev/null)" ]; }
running() { systemctl is-active --quiet "$1" 2>/dev/null; }

systemd_cryptsetup() {
	local b
	for b in /usr/lib/systemd/systemd-cryptsetup /lib/systemd/systemd-cryptsetup /usr/bin/systemd-cryptsetup; do
		if [ -x "$b" ]; then
			"$b" attach "$@"
			return
		fi
	done
	return 127
}

unlock() {
	no_udev
	case $UNLOCK in
	keyfile)
		[ -r "$KEYFILE" ] || die "the keyfile $KEYFILE is missing: unlock with the recovery passphrase (cryptsetup open $SOURCE $MAPPER), then $0 open"
		cryptsetup open --type luks2 --key-file "$KEYFILE" "$SOURCE" "$MAPPER"
		;;
	tpm2)
		# headless: a boot never waits at a prompt; it fails, and says why.
		cryptsetup open --type luks2 --token-only "$SOURCE" "$MAPPER" 2>/dev/null ||
			systemd_cryptsetup "$MAPPER" "$SOURCE" - tpm2-device=auto,headless=true ||
			die "the TPM did not unlock $SOURCE (a firmware or Secure Boot change?): unlock with the recovery passphrase (cryptsetup open $SOURCE $MAPPER), then re-enrol (deploy/README.md, \"Recovery\")"
		;;
	*) die "UNLOCK=$UNLOCK: keyfile or tpm2" ;;
	esac
	is_open || die "unlocked, but /dev/mapper/$MAPPER did not appear"
}

open() {
	mkdir -p "$MOUNT"
	if ! is_mounted; then
		is_open || unlock
		local rc=0
		# Never while it is mounted anywhere (a bind left behind).
		if [ -z "$(findmnt -rn -o TARGET -S "/dev/mapper/$MAPPER" 2>/dev/null)" ]; then
			e2fsck -p "/dev/mapper/$MAPPER" >/dev/null || rc=$?
			[ "$rc" -lt 4 ] || die "e2fsck found errors it could not fix on /dev/mapper/$MAPPER (exit $rc)"
		fi
		mount -o noatime "/dev/mapper/$MAPPER" "$MOUNT"
	fi
	[ -d "$MOUNT/guard" ] || die "$MOUNT has no guard folder: not the volume setup.sh made"
	local d
	for d in $STATE_DIRS; do
		[ -d "$MOUNT/$d" ] || continue # setup.sh moves it, then opens again
		same "/var/lib/$d" "$MOUNT/$d" && continue
		running "$d.service" && die "$d runs with its state off the volume: stop it (systemctl stop docker.socket docker containerd), then open again"
		mkdir -p "/var/lib/$d"
		mount --bind "$MOUNT/$d" "/var/lib/$d"
		# Private: under systemd mounts are shared, and a bind onto a shared
		# mount is repeated in its peers, which close would have to find.
		mount --make-private "/var/lib/$d"
	done
	say "open: $MOUNT"
}

close() {
	local d t tries=0
	for d in $STATE_DIRS; do
		running "$d.service" && die "$d is still running: stop it first (systemctl stop agentrq-rp-pro docker.socket docker containerd)"
	done
	# Every mount of it, deepest first: Docker's binds, then the volume.
	while [ -n "$(findmnt -rn -o TARGET -S "/dev/mapper/$MAPPER" 2>/dev/null)" ]; do
		tries=$((tries + 1))
		[ "$tries" -le 10 ] || die "still mounted: something holds it (fuser -vm $MOUNT)"
		for t in $(findmnt -rn -o TARGET -S "/dev/mapper/$MAPPER" | awk '{print length, $0}' | sort -rn | cut -d' ' -f2-); do
			umount "$t" 2>/dev/null || true
		done
	done
	if is_open; then
		no_udev
		cryptsetup close "$MAPPER"
	fi
	say "closed: $MOUNT"
	# Closed by hand: the unit must say so too, or Docker, which requires it,
	# would start on the bare disk. Its ExecStop is this, with nothing left.
	if [ -z "${INVOCATION_ID:-}" ] && systemctl -q is-active agentrq-rp-pro-volume.service 2>/dev/null; then
		systemctl stop agentrq-rp-pro-volume.service
	fi
}

case ${1:-status} in
open) open ;;
close) close ;;
status)
	if is_mounted; then echo "open: $SOURCE on $MOUNT ($UNLOCK)"; else
		echo "closed: $SOURCE ($UNLOCK)"
		exit 3
	fi
	;;
check-bind)
	[ -n "${2:-}" ] || die "check-bind DIR"
	same "/var/lib/$2" "$MOUNT/$2" || die "/var/lib/$2 is not on the encrypted volume: agentrq-rp-pro-volume open"
	;;
*) die "unknown command ${1:-} (open, close, status, check-bind)" ;;
esac
