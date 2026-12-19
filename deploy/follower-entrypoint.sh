#!/bin/sh
# Copyright 2026 Contextual, Inc. https://agentrq.com
# This notice may not be modified or removed.
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
#
# A Postgres follower's start, in the postgres image: the first time, it
# copies the leader at $LEADER (pg_basebackup, over TLS checked against the
# leader's certificate), set up to stream from it; then it starts as the
# image does. Once promoted (ctl.sh promote) it starts as a leader: the
# copy is there, and no longer a standby.
set -eu

: "${PGDATA:?the postgres image sets PGDATA}"
: "${LEADER:?setup.sh sets LEADER}"
: "${REPLICATION_PASSWORD:?setup.sh sets REPLICATION_PASSWORD}"

# The replication password, where libpq looks for it: pg_basebackup now,
# and the server's own stream later.
pgpass=/var/lib/postgresql/.pgpass
printf '%s:5432:replication:replicator:%s\n' "$LEADER" "$REPLICATION_PASSWORD" >"$pgpass"
chown postgres:postgres "$pgpass"
chmod 0600 "$pgpass"

if [ ! -s "$PGDATA/PG_VERSION" ]; then
	echo "follower: copying the leader at $LEADER"
	mkdir -p "$PGDATA"
	chown postgres:postgres "$PGDATA"
	chmod 0700 "$PGDATA"
	gosu postgres pg_basebackup -D "$PGDATA" -R -X stream -c fast \
		-d "host=$LEADER port=5432 user=replicator sslmode=verify-ca sslrootcert=/etc/agentrq/postgres/leader.crt"
	echo "follower: copied; streaming from $LEADER"
fi
exec docker-entrypoint.sh "$@"
