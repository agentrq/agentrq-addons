#!/usr/bin/env bash
# Copyright 2026 Contextual, Inc. https://agentrq.com
# This notice may not be modified or removed.
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
#
# Sets up one host of an agentrq-rp-pro deployment (deploy/README.md): the
# agentrq-rp-pro image (the agentrq-rp proxy with one agentrq-pro beside it),
# its certificate renewer, and the database this host keeps, all on an
# encrypted volume.
#
#   sudo deploy/setup.sh                       asks what it needs
#   sudo deploy/setup.sh --yes --domain ...    every answer as a flag
#
# The database, --db:
#   leader     Postgres here (the default). --follower-addr A lets a follower
#              at A replicate from it, over TLS, on --addr.
#   follower   Postgres here, following the leader at --leader, from the
#              bundle `ctl.sh follower-bundle` wrote there
#              (--join-bundle-file). agentrq-rp-pro is set up but not started:
#              one database serves one agentrq-pro. `ctl.sh promote` makes
#              this host the leader and starts it.
#   external   no Postgres here: --postgres-host, --postgres-port,
#              --postgres-user, --postgres-password-file, --postgres-db.
#              --postgres-tls require|verify-full (with --postgres-ca-file)
#              reaches it over TLS, through a pooler.
#
# The encrypted volume (LUKS2), mounted on /srv/agentrq-rp-pro, holds the
# database, every file with a secret, and Docker's own state. It unlocks at
# boot with the TPM, or a keyfile when there is none, never at a prompt; a
# recovery passphrase is printed once, and stored nowhere.
#   --volume-file F            the volume, a file (default /agentrq-rp-pro.img)
#   --volume-size S            its size (default 40% of the free space there,
#                              10G to 200G)
#   --volume-device D          a block device instead: everything on it is erased
#   --unlock auto|tpm2|keyfile how it unlocks at boot (auto: tpm2 with a TPM)
#   --volume-name N            its device-mapper name (default agentrq-rp-pro):
#                              another only where hosts share a kernel (tests)
#
# Options (each asked when missing, unless --yes):
#   --domain D                 the deployment's domain: app.D, mcp.D
#   --licence-key-file F       the agentrq-rp licence key (needed)
#   --pro-licence-key-file F   agentrq-pro's licence key, and
#   --pro-licence-edition E    its edition (both optional)
#   --s3-endpoint URL --s3-region R --s3-bucket B
#   --s3-access-key-file F --s3-secret-key-file F
#   --s3-path-style on|off     off for AWS S3; on for an S3-compatible store
#                              that needs it (default off)
#   --s3-public-url URL        where clients read public files (optional)
#   --admin-email E            the CA account's contact (default admin@D)
#   --acme-directory URL       the CA (default Let's Encrypt)
#   --acme-ca-certs F          roots for the CA's directory, for a test CA
#   --region R --region-home yes|no   a regional deployment (optional)
#   --addr A                   this host's private address (a leader with a
#                              follower, and a follower)
#   --import-secrets F         KEY=VALUE lines: JWT_SECRET,
#                              WORKSPACE_TOKEN_KEY (32 bytes),
#                              ROOT_ACCESS_TOKEN, PROMETHEUS_TOKEN (32): those of
#                              the deployment an existing database belongs to
#   --image I                  default docker.io/agentrq/agentrq-rp-pro:latest
#   --public-bind A            the address 80 and 443 are published on (default all)
#   --no-start                 write everything, start nothing
#   --render D                 write the files into D, as any user, and touch
#                              neither Docker nor the system (tests)
#   --yes                      never ask: a missing answer is an error
#
# Run it again to change an answer: what it was told is kept, and so are the
# secrets it made (setup.env and secrets.env on the volume).

set -euo pipefail
umask 077

HERE=$(cd "$(dirname "$0")" && pwd)

POSTGRES_IMAGE=postgres:19.0-alpine@sha256:6b82e2d3451fb17269ec8993e3aaad8e02f8d729c8c207a0a3cb83a3e938b6b8
PGBOUNCER_IMAGE=edoburu/pgbouncer:latest@sha256:60da975e9d47dd4785df5f855ee803dd54a185cc9509a6c81497b18756cabc08
DEFAULT_IMAGE=docker.io/agentrq/agentrq-rp-pro:latest
LETS_ENCRYPT=https://acme-v02.api.letsencrypt.org/directory
# The uids the images run as: agentrq-rp-pro's nobody, Postgres's and
# PgBouncer's postgres (alpine).
APP_UID=65534
PG_UID=70
# Off the volume: what opens it.
CONF_DIR=/etc/agentrq-rp-pro
VOLUME_CONF=$CONF_DIR/volume.conf
VOLUME_BIN=/usr/local/sbin/agentrq-rp-pro-volume
UNIT_DIR=/etc/systemd/system

say() { printf 'setup: %s\n' "$*" >&2; }
die() {
	printf 'setup: %s\n' "$*" >&2
	exit 1
}

# ---- options

KNOWN="domain licence-key-file pro-licence-key-file pro-licence-edition s3-endpoint s3-region s3-bucket s3-access-key-file s3-secret-key-file s3-path-style s3-public-url admin-email acme-directory acme-ca-certs region region-home db addr follower-addr leader join-bundle-file postgres-host postgres-port postgres-user postgres-password-file postgres-db postgres-tls postgres-ca-file import-secrets image public-bind render volume-file volume-size volume-device volume-name unlock"
declare -A OPT=()
YES=no START=yes
while [ $# -gt 0 ]; do
	k=""
	case $1 in
	--yes) YES=yes ;;
	--no-start) START=no ;;
	-h | --help)
		sed -n '5,/^$/p' "$0" | sed 's/^# \{0,1\}//'
		exit 0
		;;
	--*=*)
		k=${1%%=*} k=${k#--}
		OPT[$k]=${1#*=}
		;;
	--*)
		k=${1#--}
		[ $# -ge 2 ] || die "--$k needs a value"
		OPT[$k]=$2
		shift
		;;
	*) die "unknown argument: $1 (--help)" ;;
	esac
	if [ -n "$k" ]; then
		case " $KNOWN " in *" $k "*) ;; *) die "unknown option --$k (--help)" ;; esac
	fi
	shift
done
opt() { printf '%s' "${OPT[$1]:-}"; }
interactive() { [ "$YES" = no ] && [ -t 0 ]; }

RENDER=$(opt render)
if [ -n "$RENDER" ]; then
	MOUNT=$RENDER
else
	[ "$(id -u)" = 0 ] || die "run it as root (sudo), or with --render DIR to only write the files"
	MOUNT=/srv/agentrq-rp-pro
fi
DIR=$MOUNT/deploy
DATA=$MOUNT/data

# kv FILE KEY: a KEY=VALUE file's value, or nothing.
kv() {
	[ -f "$1" ] || return 0
	local line
	while IFS= read -r line || [ -n "$line" ]; do
		case $line in "$2="*) printf '%s' "${line#*=}" ;; esac
	done <"$1"
}
SAVED=$DIR/setup.env
SECRETS=$DIR/secrets.env
saved() { kv "$SAVED" "$1"; }
secret() { kv "$SECRETS" "$1"; }

# ask VAR PROMPT DEFAULT [CHECK [FLAG]]: the flag's value, else the answer,
# else the default (the last run's answer first). With --yes, no answer is
# the default, and no default an error. FLAG defaults to VAR, lowercased.
ask() {
	local var=$1 prompt=$2 def=$3 check=${4:-true} flag=${5:-} v
	[ -n "$flag" ] || flag=$(tr '_' '-' <<<"${var,,}")
	v=$(opt "$flag")
	if [ -z "$v" ] && interactive; then
		read -r -p "$prompt${def:+ [$def]}: " v
	fi
	v=${v:-$def}
	[ -n "$v" ] || [ "$check" = optional ] || die "--$flag is needed"
	if [ -n "$v" ] && [ "$check" != true ] && [ "$check" != optional ]; then
		"$check" "$v" || die "--$flag: $v $("${check}_why")"
	fi
	printf -v "$var" '%s' "$v"
}
is_domain() { [[ $1 =~ ^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$ ]]; }
is_domain_why() { echo "is not a lowercase DNS name"; }
is_db() { [[ $1 =~ ^(leader|follower|external)$ ]]; }
is_db_why() { echo "is not leader, follower or external"; }
is_ip() { [[ $1 =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]]; }
is_ip_why() { echo "is not an IPv4 address"; }
is_url() { [[ $1 =~ ^https?://[^[:space:]]+$ ]]; }
is_url_why() { echo "is not an http(s) URL"; }
is_onoff() { [[ $1 =~ ^(on|off)$ ]]; }
is_onoff_why() { echo "is not on or off"; }
is_yesno() { [[ $1 =~ ^(yes|no)$ ]]; }
is_yesno_why() { echo "is not yes or no"; }
is_tls() { [[ $1 =~ ^(off|require|verify-full)$ ]]; }
is_tls_why() { echo "is not off, require or verify-full"; }
is_port() { [[ $1 =~ ^[0-9]+$ ]] && [ "$1" -ge 1 ] && [ "$1" -le 65535 ]; }
is_port_why() { echo "is not a port"; }
is_file() { [ -r "$1" ] && [ -s "$1" ]; }
is_file_why() { echo "is not a readable, non-empty file"; }
is_name() { [[ $1 =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]]; }
is_name_why() { echo "is not a plain Postgres name"; }
is_label() { [[ $1 =~ ^[a-z][a-z0-9]{0,10}$ ]]; }
is_label_why() { echo "is not a short lowercase label"; }
is_host() { [[ $1 =~ ^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$ ]]; }
is_host_why() { echo "is not a host name or address"; }

# first LINE of a file, without its newline.
first_line() {
	local l=""
	IFS= read -r l <"$1" || true
	printf '%s' "$l"
}

# ---- the host: packages, and the volume when it exists already

has_tpm() { [ -c /dev/tpmrm0 ] || [ -c /dev/tpm0 ]; }
compose_ok() { docker compose version >/dev/null 2>&1; }

# packages: what this host lacks, installed with apt when it has it.
packages() {
	local need=() c
	declare -A pkg=([cryptsetup]=cryptsetup [mkfs.ext4]=e2fsprogs [e2fsck]=e2fsprogs [dmsetup]=dmsetup
		[openssl]=openssl [findmnt]=util-linux [fallocate]=util-linux [base64]=coreutils [tar]=tar
		[systemctl]=systemd)
	for c in "${!pkg[@]}"; do command -v "$c" >/dev/null || need+=("${pkg[$c]}"); done
	if [ "$1" = tpm2 ] && ! command -v systemd-cryptenroll >/dev/null; then need+=(systemd-cryptsetup); fi
	if ! command -v docker >/dev/null; then
		need+=(docker.io docker-compose-v2)
	elif ! compose_ok; then
		need+=(docker-compose-v2)
	fi
	[ "${#need[@]}" -gt 0 ] || return 0
	mapfile -t need < <(printf '%s\n' "${need[@]}" | sort -u)
	command -v apt-get >/dev/null || die "missing: ${need[*]}: install them, then run setup.sh again"
	if interactive; then
		local a
		read -r -p "Install ${need[*]} with apt-get? [y/N] " a
		[[ $a =~ ^[Yy] ]] || die "missing: ${need[*]}"
	fi
	say "installing ${need[*]}"
	apt-get update -qq >/dev/null || die "apt-get update failed"
	DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "${need[@]}" >/dev/null || die "apt-get could not install ${need[*]}"
	compose_ok || die "docker compose does not run after the install: install Docker Engine with its compose plugin (https://docs.docker.com/engine/install/)"
}

UNLOCK=$(opt unlock)
UNLOCK=${UNLOCK:-auto}
case $UNLOCK in
auto) if has_tpm; then UNLOCK=tpm2; else UNLOCK=keyfile; fi ;;
tpm2) has_tpm || [ -n "$RENDER" ] || die "--unlock tpm2: this host has no TPM" ;;
keyfile) ;;
*) die "--unlock: auto, tpm2 or keyfile" ;;
esac
if [ -z "$RENDER" ]; then
	if [ -f "$VOLUME_CONF" ]; then
		# Set up before: open the volume, where the earlier answers are.
		packages "$(kv "$VOLUME_CONF" UNLOCK)"
		install -m 0755 "$HERE/volume.sh" "$VOLUME_BIN"
		"$VOLUME_BIN" open
	else
		packages "$UNLOCK"
	fi
fi

# ---- a follower's bundle: the leader's answers and secrets

BUNDLE_DIR=""
if [ -n "$(opt join-bundle-file)" ]; then
	is_file "$(opt join-bundle-file)" || die "--join-bundle-file: $(opt join-bundle-file) $(is_file_why)"
	# In memory where there is a tmpfs: it holds every secret.
	if [ -d /dev/shm ] && [ -w /dev/shm ]; then BUNDLE_DIR=$(mktemp -d -p /dev/shm); else BUNDLE_DIR=$(mktemp -d); fi
	trap 'rm -rf "$BUNDLE_DIR"' EXIT
	base64 -d <"$(opt join-bundle-file)" | tar -xz -C "$BUNDLE_DIR" ||
		die "--join-bundle-file: not a bundle from ctl.sh follower-bundle"
	[ -f "$BUNDLE_DIR/setup.env" ] && [ -f "$BUNDLE_DIR/secrets.env" ] && [ -f "$BUNDLE_DIR/server.crt" ] ||
		die "--join-bundle-file: the bundle lacks setup.env, secrets.env or server.crt"
fi
# from_bundle KEY: the leader's answer, which a follower keeps.
from_bundle() { [ -z "$BUNDLE_DIR" ] || kv "$BUNDLE_DIR/setup.env" "$1"; }

# ---- the answers

# own KEY FALLBACK: this host's last answer, else FALLBACK.
own() {
	local v
	v=$(saved "$1")
	printf '%s' "${v:-$2}"
}
# def KEY FALLBACK: this host's last answer, else the leader's (what the
# whole deployment shares), else FALLBACK. What is this host's own (the
# database's role, its addresses, its binding) never comes from the bundle.
def() {
	local v
	v=$(saved "$1")
	[ -n "$v" ] || v=$(from_bundle "$1")
	printf '%s' "${v:-$2}"
}

ask DB "Database here (leader, follower, external)" "$(own DB "$([ -n "$BUNDLE_DIR" ] && echo follower || echo leader)")" is_db
ask DOMAIN "Domain (clients use app.<domain> and mcp.<domain>)" "$(def DOMAIN "")" is_domain
ask REGION "Region label (empty for none)" "$(def REGION "")" optional
[ -z "$REGION" ] || is_label "$REGION" || die "--region: $REGION $(is_label_why)"
REGION_HOME=no
[ -z "$REGION" ] || ask REGION_HOME "Is $REGION the home region (yes, no)" "$(def REGION_HOME yes)" is_yesno
ask IMAGE "agentrq-rp-pro image" "$(def IMAGE "$DEFAULT_IMAGE")"
ask PUBLIC_BIND "Address to publish 80 and 443 on" "$(own PUBLIC_BIND 0.0.0.0)" is_ip
ask S3_ENDPOINT "S3 endpoint (https://s3.<region>.amazonaws.com, or your S3's)" "$(def S3_ENDPOINT "")" is_url
ask S3_REGION "S3 region" "$(def S3_REGION us-east-1)"
ask S3_BUCKET "S3 bucket" "$(def S3_BUCKET "")"
ask S3_PATH_STYLE "S3 path-style addressing (on, off)" "$(def S3_PATH_STYLE off)" is_onoff
ask S3_PUBLIC_URL "S3 public URL for clients (empty for the endpoint)" "$(def S3_PUBLIC_URL "")" optional
[ -z "$S3_PUBLIC_URL" ] || is_url "$S3_PUBLIC_URL" || die "--s3-public-url: $S3_PUBLIC_URL $(is_url_why)"
ask ADMIN_EMAIL "The CA account's email" "$(def ADMIN_EMAIL "admin@$DOMAIN")"
ask ACME_DIRECTORY "ACME directory" "$(def ACME_DIRECTORY "$LETS_ENCRYPT")" is_url
ask PRO_LICENCE_EDITION "agentrq-pro licence edition (empty for none)" "$(def PRO_LICENCE_EDITION "")" optional

ADDR="" FOLLOWER_ADDR="" LEADER=""
PG_HOST=db PG_PORT=5432 PG_USER=agentrq PG_DB=agentrq PG_TLS=off
case $DB in
leader)
	ask FOLLOWER_ADDR "A follower's private address (empty for none)" "$(saved FOLLOWER_ADDR)" optional
	if [ -n "$FOLLOWER_ADDR" ]; then
		is_ip "$FOLLOWER_ADDR" || die "--follower-addr: $FOLLOWER_ADDR $(is_ip_why)"
		ask ADDR "This host's private address, which the follower reaches" "$(saved ADDR)" is_ip
	fi
	;;
follower)
	[ -n "$BUNDLE_DIR" ] || [ -f "$DIR/pg/leader.crt" ] ||
		die "a follower needs --join-bundle-file: run \`ctl.sh follower-bundle >FILE\` on the leader, set up with --follower-addr"
	ask LEADER "The leader's private address" "$(def LEADER "$(from_bundle ADDR)")" is_ip
	ask ADDR "This host's private address" "$(saved ADDR)" is_ip
	if [ -n "$BUNDLE_DIR" ] && [ "$(from_bundle FOLLOWER_ADDR)" != "$ADDR" ]; then
		die "the leader admits a follower at $(from_bundle FOLLOWER_ADDR), not $ADDR: run setup.sh there with --follower-addr $ADDR, then make a new bundle"
	fi
	;;
external)
	ask PG_HOST "Database host" "$(saved PG_HOST)" is_host postgres-host
	ask PG_PORT "Database port" "$(own PG_PORT 5432)" is_port postgres-port
	ask PG_USER "Database user" "$(own PG_USER agentrq)" is_name postgres-user
	ask PG_DB "Database name" "$(own PG_DB agentrq)" is_name postgres-db
	ask PG_TLS "TLS to the database (off, require, verify-full)" "$(own PG_TLS off)" is_tls postgres-tls
	;;
esac

# ---- the secrets: made once, kept; a follower takes the leader's

declare -A SEC=()
for k in JWT_SECRET WORKSPACE_TOKEN_KEY ROOT_ACCESS_TOKEN CLUSTER_SECRET PROMETHEUS_TOKEN POSTGRES_PASSWORD REPLICATION_PASSWORD S3_ACCESS_KEY S3_SECRET_KEY PRO_LICENCE_KEY EXTERNAL_PG_PASSWORD; do
	SEC[$k]=$(secret "$k")
	if [ -z "${SEC[$k]}" ] && [ -n "$BUNDLE_DIR" ]; then
		SEC[$k]=$(kv "$BUNDLE_DIR/secrets.env" "$k")
	fi
done
# random N: N characters of [A-Za-z0-9] from the kernel's generator.
random() {
	local s=""
	while [ "${#s}" -lt "$1" ]; do
		s+=$(head -c 64 /dev/urandom | base64 | tr -d '/+=\n')
	done
	printf '%s' "${s:0:$1}"
}
if [ -n "$(opt import-secrets)" ]; then
	f=$(opt import-secrets)
	is_file "$f" || die "--import-secrets: $f $(is_file_why)"
	[ -n "$(kv "$f" JWT_SECRET)" ] && [ -n "$(kv "$f" WORKSPACE_TOKEN_KEY)" ] ||
		die "--import-secrets: $f must hold JWT_SECRET and WORKSPACE_TOKEN_KEY"
	for k in JWT_SECRET WORKSPACE_TOKEN_KEY ROOT_ACCESS_TOKEN PROMETHEUS_TOKEN; do
		v=$(kv "$f" "$k")
		[ -z "$v" ] || SEC[$k]=$v
	done
fi
[ -z "${SEC[WORKSPACE_TOKEN_KEY]}" ] || [ "${#SEC[WORKSPACE_TOKEN_KEY]}" -eq 32 ] ||
	die "WORKSPACE_TOKEN_KEY must be 32 bytes (agentrq encrypts its settings with it), not ${#SEC[WORKSPACE_TOKEN_KEY]}"
# The proxy takes a Prometheus token of exactly 32 characters.
[ -z "${SEC[PROMETHEUS_TOKEN]}" ] || [ "${#SEC[PROMETHEUS_TOKEN]}" -eq 32 ] ||
	die "PROMETHEUS_TOKEN must be 32 characters (the proxy refuses another length), not ${#SEC[PROMETHEUS_TOKEN]}"
for kl in JWT_SECRET:48 WORKSPACE_TOKEN_KEY:32 ROOT_ACCESS_TOKEN:40 CLUSTER_SECRET:48 PROMETHEUS_TOKEN:32 POSTGRES_PASSWORD:40 REPLICATION_PASSWORD:40; do
	k=${kl%%:*}
	[ -n "${SEC[$k]}" ] || SEC[$k]=$(random "${kl#*:}")
done
# secret_file KEY FLAG PROMPT: a secret read from a file flag, else the kept
# one, else asked, unechoed.
secret_file() {
	local f
	f=$(opt "$2")
	if [ -n "$f" ]; then
		is_file "$f" || die "--$2: $f $(is_file_why)"
		SEC[$1]=$(first_line "$f")
	fi
	if [ -z "${SEC[$1]}" ] && interactive; then
		read -r -s -p "$3: " "SEC[$1]"
		echo >&2
	fi
}
secret_file S3_ACCESS_KEY s3-access-key-file "S3 access key"
secret_file S3_SECRET_KEY s3-secret-key-file "S3 secret key"
[ -n "${SEC[S3_ACCESS_KEY]}" ] && [ -n "${SEC[S3_SECRET_KEY]}" ] ||
	die "the S3 keys are needed: --s3-access-key-file and --s3-secret-key-file"
if [ -n "$(opt pro-licence-key-file)" ]; then
	secret_file PRO_LICENCE_KEY pro-licence-key-file "agentrq-pro licence key"
fi
[ -z "${SEC[PRO_LICENCE_KEY]}" ] || [ -n "$PRO_LICENCE_EDITION" ] ||
	die "--pro-licence-edition is needed with agentrq-pro's licence key"
if [ "$DB" = external ]; then
	secret_file EXTERNAL_PG_PASSWORD postgres-password-file "Database password"
	[ -n "${SEC[EXTERNAL_PG_PASSWORD]}" ] || die "--postgres-password-file is needed with --db external"
fi
for k in "${!SEC[@]}"; do
	case ${SEC[$k]} in *$'\n'* | *$'\r'*) die "$k holds a line break" ;; esac
done

# The proxy's licence key: a file of its own, which the containers read.
LICENCE_SRC=$(opt licence-key-file)
[ -n "$LICENCE_SRC" ] || [ -z "$BUNDLE_DIR" ] || [ ! -s "$BUNDLE_DIR/licence.key" ] || LICENCE_SRC=$BUNDLE_DIR/licence.key
if [ -z "$LICENCE_SRC" ] && [ ! -s "$DIR/licence.key" ]; then
	ask LICENCE_SRC "The agentrq-rp licence key file" "" is_file licence-key-file
fi
[ -z "$LICENCE_SRC" ] || is_file "$LICENCE_SRC" || die "--licence-key-file: $LICENCE_SRC $(is_file_why)"

ACME_CA_SRC=$(opt acme-ca-certs)
[ -n "$ACME_CA_SRC" ] || [ -z "$BUNDLE_DIR" ] || [ ! -s "$BUNDLE_DIR/acme-ca.pem" ] || ACME_CA_SRC=$BUNDLE_DIR/acme-ca.pem
[ -z "$ACME_CA_SRC" ] || is_file "$ACME_CA_SRC" || die "--acme-ca-certs: $ACME_CA_SRC $(is_file_why)"
PG_CA_SRC=$(opt postgres-ca-file)
if [ "$DB" = external ] && [ "$PG_TLS" = verify-full ] && [ -z "$PG_CA_SRC" ] && [ ! -s "$DIR/pgbouncer/ca.crt" ]; then
	die "--postgres-ca-file is needed with --postgres-tls verify-full"
fi
[ -z "$PG_CA_SRC" ] || is_file "$PG_CA_SRC" || die "--postgres-ca-file: $PG_CA_SRC $(is_file_why)"

# ---- the encrypted volume, the first time

# libdevmapper makes the /dev/mapper nodes itself when no udev can: none
# runs, or this is a container, whose udev hears no kernel events.
no_udev() {
	if systemd-detect-virt -c -q 2>/dev/null || ! pgrep -x systemd-udevd >/dev/null; then
		export DM_DISABLE_UDEV=1
	fi
}
# passphrase: 8 groups of 5 from 32 unambiguous letters and digits (200 bits).
passphrase() {
	local s="" out="" i
	while [ "${#s}" -lt 40 ]; do
		s+=$(head -c 256 /dev/urandom | LC_ALL=C tr -dc 'A-HJ-NP-Z2-9')
	done
	for i in 0 5 10 15 20 25 30 35; do out+=${s:i:5}-; done
	printf '%s' "${out%-}"
}
# size_g S: a size such as 40G, 512M or 1T, in whole GiB.
size_g() {
	local n=${1%[GgMmTt]} u=${1: -1}
	[[ $n =~ ^[0-9]+$ ]] || return 1
	case $u in
	[Gg]) echo "$n" ;;
	[Tt]) echo $((n * 1024)) ;;
	[Mm]) echo $((n / 1024)) ;;
	*) return 1 ;;
	esac
}
# format_volume SOURCE PASSPHRASE MAPPER KEYFILE: LUKS2 with the boot unlock,
# ext4, mounted. Each step says when it fails: set -e does not hold in a
# function called as a condition.
format_volume() {
	local src=$1 pass=$2 mapper=$3 keyfile=$4
	printf '%s' "$pass" | cryptsetup luksFormat --type luks2 --batch-mode --label agentrq-rp-pro --key-file=- "$src" || return 1
	case $UNLOCK in
	keyfile)
		install -d -m 0700 "$(dirname "$keyfile")" || return 1
		head -c 4096 /dev/urandom >"$keyfile" || return 1
		chmod 0400 "$keyfile" || return 1
		printf '%s' "$pass" | cryptsetup luksAddKey --batch-mode --key-file=- "$src" "$keyfile" || return 1
		;;
	tpm2)
		# PCR 7, the Secure Boot state: a kernel update keeps it; a firmware
		# or Secure Boot change needs the passphrase once.
		PASSWORD=$pass systemd-cryptenroll --tpm2-device=auto --tpm2-pcrs=7 "$src" || return 1
		;;
	esac
	printf '%s' "$pass" | cryptsetup open --type luks2 --key-file=- "$src" "$mapper" || return 1
	[ -e "/dev/mapper/$mapper" ] || dmsetup mknodes "$mapper" || return 1
	mkfs.ext4 -q -L agentrq-rp-pro "/dev/mapper/$mapper" || return 1
	install -d -m 0755 "$MOUNT" || return 1
	mount -o noatime "/dev/mapper/$mapper" "$MOUNT" || return 1
	chmod 0755 "$MOUNT" || return 1
	install -d -m 0700 "$MOUNT/guard"
}
create_volume() {
	local src made=no pass mapper keyfile=$CONF_DIR/keys/volume.key free size
	mapper=$(opt volume-name)
	mapper=${mapper:-agentrq-rp-pro}
	[[ $mapper =~ ^[a-z][a-z0-9-]{0,40}$ ]] || die "--volume-name: $mapper is not a short lowercase name"
	! dmsetup info "$mapper" >/dev/null 2>&1 || die "--volume-name: /dev/mapper/$mapper exists already"
	no_udev
	if [ -n "$(opt volume-device)" ]; then
		src=$(opt volume-device)
		[ -b "$src" ] || die "--volume-device: $src is not a block device"
		! findmnt -rn -S "$src" >/dev/null || die "--volume-device: $src is mounted"
		if interactive; then
			local a
			read -r -p "Everything on $src will be erased. Type $src to go on: " a
			[ "$a" = "$src" ] || die "not confirmed"
		elif [ "$YES" = no ]; then
			die "--volume-device erases $src: give --yes too"
		fi
		wipefs -a "$src" >/dev/null
	else
		src=$(opt volume-file)
		src=${src:-/agentrq-rp-pro.img}
		[ ! -e "$src" ] || die "$src exists, and no setup names it: move it away, or give another --volume-file"
		[ -d "$(dirname "$src")" ] || install -d -m 0700 "$(dirname "$src")"
		free=$(df -P -BG "$(dirname "$src")" | awk 'NR == 2 { sub("G", "", $4); print $4 }')
		if [ -n "$(opt volume-size)" ]; then
			size=$(size_g "$(opt volume-size)") || die "--volume-size: $(opt volume-size) is not a size such as 40G"
		else
			size=$((free * 40 / 100))
			[ "$size" -ge 10 ] || size=10
			[ "$size" -le 200 ] || size=200
		fi
		[ "$size" -ge 1 ] || die "--volume-size: at least 1G"
		[ $((free - size)) -ge 2 ] || die "a ${size}G volume would leave less than 2G free in $(dirname "$src") (${free}G free): give a smaller --volume-size"
		say "creating $src (${size}G)"
		fallocate -l "${size}G" "$src" 2>/dev/null || truncate -s "${size}G" "$src"
		chmod 0600 "$src"
		made=yes
	fi
	install -d -m 0755 "$CONF_DIR"
	pass=$(passphrase)
	if ! format_volume "$src" "$pass" "$mapper" "$keyfile"; then
		umount "$MOUNT" 2>/dev/null || true
		cryptsetup close "$mapper" 2>/dev/null || true
		[ "$made" = no ] || rm -f "$src"
		[ "$UNLOCK" != keyfile ] || rm -f "$keyfile"
		die "could not make the encrypted volume (above); nothing of it is left: fix that, and run setup.sh again"
	fi
	{
		echo "# Written by setup.sh: where the encrypted volume is, and how it unlocks."
		echo "# No secret here."
		echo "SOURCE=$src"
		echo "MAPPER=$mapper"
		echo "MOUNT=$MOUNT"
		echo "UNLOCK=$UNLOCK"
		echo "KEYFILE=$keyfile"
		echo "STATE_DIRS=docker containerd"
	} >"$VOLUME_CONF.new"
	chmod 0644 "$VOLUME_CONF.new"
	mv -f "$VOLUME_CONF.new" "$VOLUME_CONF"
	install -m 0755 "$HERE/volume.sh" "$VOLUME_BIN"
	cat >&2 <<EOF

  ==========================================================================
  The encrypted volume's recovery passphrase, shown this once and stored
  nowhere. Write it down and keep it offline: without it, a lost keyfile or
  a TPM that refuses means the data is gone.

      $pass

  It opens the volume by hand: cryptsetup open $src $mapper
  ==========================================================================

EOF
	pass=""
	if interactive; then
		read -r -p "Press Enter once it is written down. " _
	fi
}

if [ -z "$RENDER" ] && [ ! -f "$VOLUME_CONF" ]; then
	create_volume
fi

# ---- writing

# writef FILE MODE [OWNER]: stdin into FILE, atomically. Owners are set
# only as root, outside --render.
writef() {
	local f=$1 mode=$2 owner=${3:-} tmp
	tmp=$(mktemp "$f.XXXXXX")
	cat >"$tmp"
	chmod "$mode" "$tmp"
	[ -z "$owner" ] || [ -n "$RENDER" ] || chown "$owner" "$tmp"
	mv -f "$tmp" "$f"
}
envline() { printf '%s=%s\n' "$1" "$2"; }

# Readable folders, so the containers' users reach the files in them; each
# file says who reads it.
mkdir -p "$DIR" "$DIR/pg" "$DIR/pgbouncer"
chmod 0755 "$DIR" "$DIR/pg" "$DIR/pgbouncer"

{
	echo "# Written by setup.sh: what it was told. Secrets are in secrets.env."
	for k in DB DOMAIN REGION REGION_HOME IMAGE PUBLIC_BIND S3_ENDPOINT S3_REGION S3_BUCKET S3_PATH_STYLE S3_PUBLIC_URL ADMIN_EMAIL ACME_DIRECTORY PRO_LICENCE_EDITION ADDR FOLLOWER_ADDR LEADER PG_HOST PG_PORT PG_USER PG_DB PG_TLS; do
		envline "$k" "${!k}"
	done
	[ "$(saved PROMOTED)" != yes ] || envline PROMOTED yes
} | writef "$SAVED" 0600
{
	echo "# Written by setup.sh: the deployment's secrets. Keep a copy somewhere safe:"
	echo "# WORKSPACE_TOKEN_KEY encrypts agentrq's settings in the database."
	for k in "${!SEC[@]}"; do
		[ -z "${SEC[$k]}" ] || envline "$k" "${SEC[$k]}"
	done | sort
} | writef "$SECRETS" 0600

if [ -n "$LICENCE_SRC" ]; then
	first_line "$LICENCE_SRC" | writef "$DIR/licence.key" 0640 "0:$APP_UID"
fi
if [ -n "$ACME_CA_SRC" ]; then
	writef "$DIR/acme-ca.pem" 0644 <"$ACME_CA_SRC"
elif [ ! -f "$DIR/acme-ca.pem" ]; then
	: | writef "$DIR/acme-ca.pem" 0644
fi

# What runs here, and the files compose reads.
case $DB in
leader) profiles=leader,app ;;
follower)
	# agentrq-rp-pro only once promoted: ctl.sh promote adds it.
	if [ "$(saved PROMOTED)" = yes ]; then profiles=follower,app; else profiles=follower; fi
	;;
external) if [ "$PG_TLS" = off ]; then profiles=app; else profiles=dbtls,app; fi ;;
esac
compose_files=compose.yaml
[ -z "$FOLLOWER_ADDR" ] || compose_files=compose.yaml:db-publish.yaml
{
	echo "# Written by setup.sh: what compose reads; no secret."
	envline COMPOSE_PROJECT_NAME agentrq
	envline COMPOSE_PROFILES "$profiles"
	envline COMPOSE_FILE "$compose_files"
	envline RP_PRO_IMAGE "$IMAGE"
	envline POSTGRES_IMAGE "$POSTGRES_IMAGE"
	envline PGBOUNCER_IMAGE "$PGBOUNCER_IMAGE"
	envline DATA_DIR "$DATA"
	envline PUBLIC_BIND "$PUBLIC_BIND"
} | writef "$DIR/.env" 0644
install -m 0644 "$HERE/compose.yaml" "$DIR/compose.yaml"
install -m 0755 "$HERE/ctl.sh" "$DIR/ctl.sh"
if [ -n "$FOLLOWER_ADDR" ]; then
	{
		echo "# Written by setup.sh: the follower at $FOLLOWER_ADDR replicates from here."
		echo "services:"
		echo "  postgres:"
		echo "    ports:"
		echo "      - \"$ADDR:5432:5432\""
	} | writef "$DIR/db-publish.yaml" 0644
else
	rm -f "$DIR/db-publish.yaml"
fi

# The proxy's environment. The proxy keeps every AGENTRQ_RP_ variable to
# itself; the rest reach agentrq-pro too, as AGENTRQ_CLUSTER_SECRET and
# AGENTRQ_PROMETHEUS_TOKEN must.
path_style=true
[ "$S3_PATH_STYLE" = on ] || path_style=false
{
	envline AGENTRQ_RP_DOMAIN "$DOMAIN"
	if [ -n "$REGION" ]; then
		envline AGENTRQ_RP_REGION "$REGION"
		envline AGENTRQ_RP_REGION_HOME "$([ "$REGION_HOME" = yes ] && echo true || echo false)"
	fi
	envline AGENTRQ_RP_PUBLIC_ADDR :443
	envline AGENTRQ_RP_HTTP_ADDR :80
	envline AGENTRQ_RP_LICENSE_KEY_FILE /run/agentrq/licence.key
	envline AGENTRQ_RP_CERT_SOURCE "s3://$S3_BUCKET"
	envline AGENTRQ_RP_S3_ENDPOINT "$S3_ENDPOINT"
	envline AGENTRQ_RP_S3_REGION "$S3_REGION"
	envline AGENTRQ_RP_S3_PATH_STYLE "$path_style"
	envline AGENTRQ_RP_S3_ACCESS_KEY_ID "${SEC[S3_ACCESS_KEY]}"
	envline AGENTRQ_RP_S3_SECRET_ACCESS_KEY "${SEC[S3_SECRET_KEY]}"
	envline AGENTRQ_CLUSTER_SECRET "${SEC[CLUSTER_SECRET]}"
	envline AGENTRQ_PROMETHEUS_TOKEN "${SEC[PROMETHEUS_TOKEN]}"
} | writef "$DIR/rp.env" 0600
{
	envline AGENTRQ_RP_ACME_EMAIL "$ADMIN_EMAIL"
	envline AGENTRQ_RP_ACME_DIRECTORY "$ACME_DIRECTORY"
	[ ! -s "$DIR/acme-ca.pem" ] || envline AGENTRQ_RP_ACME_CA_CERTS /run/agentrq/acme-ca.pem
} | writef "$DIR/cert.env" 0600

# agentrq-pro's environment. The proxy sets PORT, cluster mode, its
# addresses, SSL off, the trusted proxy and the domain, and refuses
# another value for any of them: none is here.
pg_password=${SEC[POSTGRES_PASSWORD]}
[ "$DB" != external ] || pg_password=${SEC[EXTERNAL_PG_PASSWORD]}
pg_host=db pg_port=5432
if [ "$DB" = external ] && [ "$PG_TLS" = off ]; then pg_host=$PG_HOST pg_port=$PG_PORT; fi
{
	envline ENV production
	[ -n "$REGION" ] || envline AGENTRQ_BASE_URL "https://app.$DOMAIN"
	envline AGENTRQ_COOKIE_SECURE true
	envline AGENTRQ_STORAGE_DIR /_storage
	envline AGENTRQ_AUTH_JWT_SECRET "${SEC[JWT_SECRET]}"
	envline AGENTRQ_AUTH_WORKSPACE_TOKEN_KEY "${SEC[WORKSPACE_TOKEN_KEY]}"
	envline AGENTRQ_AUTH_ROOT_ACCESS_TOKEN "${SEC[ROOT_ACCESS_TOKEN]}"
	envline AGENTRQ_AUTH_ROOT_LOGIN_ENABLED true
	envline AGENTRQ_PROMETHEUS_ENABLED true
	envline AGENTRQ_SQLITE_ENABLED false
	envline AGENTRQ_POSTGRES_ENABLED true
	envline AGENTRQ_POSTGRES_HOST "$pg_host"
	envline AGENTRQ_POSTGRES_PORT "$pg_port"
	envline AGENTRQ_POSTGRES_USER "$PG_USER"
	envline AGENTRQ_POSTGRES_PASSWORD "$pg_password"
	envline AGENTRQ_POSTGRES_DBNAME "$PG_DB"
	envline AGENTRQ_S3_ENDPOINT "$S3_ENDPOINT"
	envline AGENTRQ_S3_REGION "$S3_REGION"
	envline AGENTRQ_S3_BUCKET "$S3_BUCKET"
	envline AGENTRQ_S3_ACCESS_KEY "${SEC[S3_ACCESS_KEY]}"
	envline AGENTRQ_S3_SECRET_ACCESS_KEY "${SEC[S3_SECRET_KEY]}"
	[ -z "$S3_PUBLIC_URL" ] || envline AGENTRQ_S3_PUBLIC_URL "$S3_PUBLIC_URL"
	for s in SKILLS ARTIFACTS PANO HOOKS; do envline "AGENTRQ_${s}_STORAGE" s3; done
	if [ -n "${SEC[PRO_LICENCE_KEY]}" ]; then
		envline AGENTRQ_LICENSE_EDITION "$PRO_LICENCE_EDITION"
		envline AGENTRQ_LICENSE_KEY "${SEC[PRO_LICENCE_KEY]}"
	fi
} | writef "$DIR/pro.env" 0600

# The database here.
if [ "$DB" = leader ] || [ "$DB" = follower ]; then
	{
		envline POSTGRES_USER agentrq
		envline POSTGRES_PASSWORD "${SEC[POSTGRES_PASSWORD]}"
		envline POSTGRES_DB agentrq
		if [ "$DB" = follower ]; then
			envline LEADER "$LEADER"
			envline REPLICATION_PASSWORD "${SEC[REPLICATION_PASSWORD]}"
		fi
	} | writef "$DIR/postgres.env" 0600
	{
		echo "# Written by setup.sh."
		echo "# TYPE   DATABASE     USER        ADDRESS            METHOD"
		echo "local    all          all                            trust"
		echo "host     all          all         127.0.0.1/32       scram-sha-256"
		echo "host     all          agentrq     samenet            scram-sha-256"
		[ -z "$FOLLOWER_ADDR" ] || echo "hostssl  replication  replicator  $FOLLOWER_ADDR/32 scram-sha-256"
	} | writef "$DIR/pg/pg_hba.conf" 0644
	# The server's TLS certificate, made once: a follower checks the
	# leader's against the copy in its bundle.
	if [ ! -s "$DIR/pg/server.crt" ] || [ ! -s "$DIR/pg/server.key" ]; then
		command -v openssl >/dev/null || die "openssl is needed, for the database's certificate"
		openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 3650 \
			-subj "/CN=${ADDR:-agentrq-db}" -keyout "$DIR/pg/server.key.new" -out "$DIR/pg/server.crt.new" 2>/dev/null ||
			die "openssl could not make the database's certificate"
		chmod 0600 "$DIR/pg/server.key.new"
		chmod 0644 "$DIR/pg/server.crt.new"
		[ -n "$RENDER" ] || chown "$PG_UID:$PG_UID" "$DIR/pg/server.key.new"
		mv -f "$DIR/pg/server.key.new" "$DIR/pg/server.key"
		mv -f "$DIR/pg/server.crt.new" "$DIR/pg/server.crt"
	fi
	if [ "$DB" = follower ]; then
		[ -z "$BUNDLE_DIR" ] || install -m 0644 "$BUNDLE_DIR/server.crt" "$DIR/pg/leader.crt"
		install -m 0644 "$HERE/follower-entrypoint.sh" "$DIR/pg/follower-entrypoint.sh"
	fi
	mkdir -p "$DATA/postgres"
	chmod 0700 "$DATA" "$DATA/postgres"
	[ -n "$RENDER" ] || chown "$PG_UID:$PG_UID" "$DATA/postgres"
else
	rm -f "$DIR/postgres.env"
fi

# The pooler to an external database over TLS.
if [ "$DB" = external ] && [ "$PG_TLS" != off ]; then
	if [ -n "$PG_CA_SRC" ]; then writef "$DIR/pgbouncer/ca.crt" 0644 <"$PG_CA_SRC"; fi
	{
		echo "; Written by setup.sh: agentrq connects with sslmode=disable, so it reaches"
		echo "; this pooler on the bridge, and the pooler reaches the database over TLS."
		echo "[databases]"
		echo "$PG_DB = host=$PG_HOST port=$PG_PORT dbname=$PG_DB"
		echo
		echo "[pgbouncer]"
		echo "listen_addr = 0.0.0.0"
		echo "listen_port = 5432"
		echo "unix_socket_dir ="
		echo "auth_type = scram-sha-256"
		echo "auth_file = /etc/agentrq/pgbouncer/userlist.txt"
		echo "pool_mode = session"
		echo "max_client_conn = 2000"
		echo "default_pool_size = 500"
		echo "server_tls_sslmode = $PG_TLS"
		[ "$PG_TLS" != verify-full ] || echo "server_tls_ca_file = /etc/agentrq/pgbouncer/ca.crt"
		echo "ignore_startup_parameters = extra_float_digits"
	} | writef "$DIR/pgbouncer/pgbouncer.ini" 0644
	printf '"%s" "%s"\n' "$PG_USER" "${SEC[EXTERNAL_PG_PASSWORD]//\"/\"\"}" |
		writef "$DIR/pgbouncer/userlist.txt" 0600 "$PG_UID:$PG_UID"
fi

say "wrote $DIR (database: $DB, profiles: $profiles)"
[ -z "$RENDER" ] || exit 0

# ---- the host: boot order, and Docker's state on the volume

units() {
	local src_dir
	src_dir=$(dirname "$(kv "$VOLUME_CONF" SOURCE)")
	writef "$UNIT_DIR/agentrq-rp-pro-volume.service" 0644 <<EOF
# Written by setup.sh: unlocks and mounts agentrq-rp-pro's encrypted volume
# (TPM2 or the keyfile, never a prompt), and binds Docker's state onto it.
# Docker and agentrq-rp-pro start only after it.
[Unit]
Description=agentrq-rp-pro encrypted volume
RequiresMountsFor=$src_dir $CONF_DIR
After=local-fs.target
Before=docker.service containerd.service agentrq-rp-pro.service
# No start limit: while it cannot open (no keyfile, a TPM that refuses),
# docker.socket asks for it on every connection, and a limit reached then
# would refuse the start that follows the fix.
StartLimitIntervalSec=0

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=$VOLUME_BIN open
ExecStop=$VOLUME_BIN close
TimeoutStartSec=5min

[Install]
WantedBy=multi-user.target
EOF
	writef "$UNIT_DIR/agentrq-rp-pro.service" 0644 <<EOF
# Written by setup.sh: the containers up once the volume is open and Docker
# runs; stopped before either goes.
[Unit]
Description=agentrq-rp-pro
Requires=agentrq-rp-pro-volume.service docker.service
After=agentrq-rp-pro-volume.service docker.service network-online.target
Wants=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=$DIR/ctl.sh up
ExecStop=$DIR/ctl.sh stop
TimeoutStartSec=15min
TimeoutStopSec=3min

[Install]
WantedBy=multi-user.target
EOF
	local svc
	for svc in docker containerd; do
		install -d -m 0755 "$UNIT_DIR/$svc.service.d"
		writef "$UNIT_DIR/$svc.service.d/10-agentrq-rp-pro.conf" 0644 <<EOF
# Written by setup.sh: $svc keeps its state on agentrq-rp-pro's encrypted
# volume, so it never starts before it, nor on the bare disk.
[Unit]
Requires=agentrq-rp-pro-volume.service
After=agentrq-rp-pro-volume.service

[Service]
ExecStartPre=$VOLUME_BIN check-bind $svc
EOF
	done
	ln -sfn "$DIR/ctl.sh" /usr/local/sbin/agentrq-rp-pro
	systemctl daemon-reload
	systemctl enable agentrq-rp-pro-volume.service agentrq-rp-pro.service >/dev/null 2>&1
}

# Docker's state onto the volume, once: a container's environment, secrets
# included, is written there. The copies on the host's disk are left, unused.
docker_state() {
	local d move=no
	for d in docker containerd; do [ -d "$MOUNT/$d" ] || move=yes; done
	if [ "$move" = yes ]; then
		say "moving Docker's state onto the encrypted volume (Docker stops for it)"
		systemctl stop docker.socket docker.service containerd.service 2>/dev/null || true
		for d in docker containerd; do
			[ ! -d "$MOUNT/$d" ] || continue
			rm -rf "$MOUNT/$d.part"
			install -d -m 0710 "$MOUNT/$d.part"
			[ ! -d "/var/lib/$d" ] || cp -a "/var/lib/$d/." "$MOUNT/$d.part/"
			mv "$MOUNT/$d.part" "$MOUNT/$d"
		done
	fi
	if ! "$VOLUME_BIN" check-bind docker 2>/dev/null || ! "$VOLUME_BIN" check-bind containerd 2>/dev/null; then
		systemctl stop docker.socket docker.service containerd.service 2>/dev/null || true
	fi
	systemctl start agentrq-rp-pro-volume.service
	"$VOLUME_BIN" open
	systemctl start containerd.service 2>/dev/null || true
	systemctl start docker.service
	compose_ok || die "Docker did not start on the volume: systemctl status docker"
}

units
docker_state
if [ "$START" = no ]; then
	say "not started (--no-start): agentrq-rp-pro up starts it"
	exit 0
fi
"$DIR/ctl.sh" up
case $DB in
follower) say "following $LEADER. agentrq-rp-pro starts here with \`agentrq-rp-pro promote\`, once the leader is gone for good" ;;
*) say "started: https://app.$DOMAIN once the certificate is issued (agentrq-rp-pro status)" ;;
esac
