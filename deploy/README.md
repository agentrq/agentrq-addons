<!--
Copyright 2026 Contextual, Inc. https://agentrq.com
This notice may not be modified or removed.
SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
-->

# Deploying agentrq-rp-pro

`setup.sh` sets up one server running the **agentrq-rp-pro** image, which
holds the agentrq-rp proxy with one agentrq-pro beside it. agentrq-pro listens
on loopback inside the container and is never published: every request goes
through the proxy. The proxy serves TLS on 443 with a certificate it obtains
and renews itself (Let's Encrypt, HTTP-01 on port 80), and answers port 80
with a redirect.

One agentrq-pro serves one database. A server keeps that database itself
(the **leader**), or uses one elsewhere (**external**). A second server can
keep a hot copy (the **follower**), ready to take over with one command.

| Layout | Server 1 | Server 2 |
|---|---|---|
| One server | `--db leader`: agentrq-rp-pro, Postgres | |
| With a hot standby | `--db leader --follower-addr B`: agentrq-rp-pro, Postgres | `--db follower`: Postgres following server 1; agentrq-rp-pro starts on `promote` |
| External database | `--db external`: agentrq-rp-pro, plus a TLS pooler when the database needs TLS | |

## What you need

- A server with **Ubuntu** (or another apt-based system) and systemd, and
  root. setup.sh installs Docker, cryptsetup and the rest with apt when they
  are missing.
- Ports **80 and 443** open to the internet, and DNS for `app.<domain>` and
  `mcp.<domain>` pointing at the server (`<region>.app.<domain>` with
  `--region`).
- An **S3 bucket**, on AWS S3 or a compatible store: agentrq-pro keeps skills,
  artifacts, Pano files and hooks there, and the proxy keeps its certificate
  there. MinIO is used only in this kit's tests.
- An **agentrq-rp licence key** (`--licence-key-file`). The proxy refuses to
  start without one. agentrq-pro's own licence key is optional
  (`--pro-licence-key-file` with `--pro-licence-edition`).

## One server

```sh
sudo ./setup.sh \
  --domain example.com \
  --licence-key-file ./agentrq-rp.key \
  --s3-endpoint https://s3.eu-west-1.amazonaws.com --s3-region eu-west-1 \
  --s3-bucket example-agentrq \
  --s3-access-key-file ./s3-access-key --s3-secret-key-file ./s3-secret-key
```

Leave out any answer and setup.sh asks for it; with `--yes` it never asks,
and a missing answer is an error. It prints the encrypted volume's
**recovery passphrase** once: write it down. Then:

```sh
agentrq-rp-pro status     # the containers, and the proxy's readiness
agentrq-rp-pro logs app   # the proxy's and agentrq-pro's logs
agentrq-rp-pro update     # pull the image again (:latest) and restart
```

`https://app.example.com` serves once the certificate is issued, usually
within a minute. The admin console is at `https://app.example.com/admin/login`:
sign in with `ROOT_ACCESS_TOKEN` from `/srv/agentrq-rp-pro/deploy/secrets.env`.

Run setup.sh again to change an answer. Your earlier answers and the
secrets it made are kept, on the volume.

## A hot standby

On the leader, name the follower's private address and the leader's own:

```sh
sudo ./setup.sh --follower-addr 10.0.0.12 --addr 10.0.0.11   # with the answers above
sudo agentrq-rp-pro follower-bundle >/srv/agentrq-rp-pro/bundle
```

The bundle holds every secret of the deployment. Copy it to the follower
only, into memory, and delete it on both servers once used:

```sh
scp leader:/srv/agentrq-rp-pro/bundle /dev/shm/bundle         # on the follower
sudo ./setup.sh --db follower --join-bundle-file /dev/shm/bundle --addr 10.0.0.12
rm /dev/shm/bundle                                            # and on the leader
```

The follower copies the leader's database (pg_basebackup over TLS, checked
against the leader's certificate) and then streams every change. Its
agentrq-rp-pro is installed but not started, because one database serves one
agentrq-pro.

When the leader is gone for good, run this on the follower:

```sh
sudo agentrq-rp-pro promote
```

Its Postgres becomes the leader and agentrq-rp-pro starts, with the
certificate already in the bucket. Point DNS at it. The old leader must never
serve again: set it up anew, as the new leader's follower.

On the leader, Postgres is published on `--addr` alone, and only for the
follower: `pg_hba.conf` admits replication from `--follower-addr` alone,
over TLS, with a password. Docker's published ports bypass ufw, so keep that
address on a private network, or filter it in the `DOCKER-USER` chain.

## An external database

```sh
sudo ./setup.sh --db external --postgres-host db.internal --postgres-port 5432 \
  --postgres-user agentrq --postgres-db agentrq --postgres-password-file ./pg-password \
  --postgres-tls verify-full --postgres-ca-file ./db-ca.pem   # with the answers above
```

agentrq-pro connects to Postgres without TLS. With `--postgres-tls`
(`require` or `verify-full`), it connects to a PgBouncer on the server's
private bridge instead, and PgBouncer connects to the database over TLS.
Without that flag, agentrq-pro connects to the database directly. The
database needs Postgres 14 or later.

## The encrypted volume

Everything the server keeps sits on a LUKS2 volume mounted on
`/srv/agentrq-rp-pro`: the database, the env files with every secret, the
licence key, and Docker's own state (`/var/lib/docker` and
`/var/lib/containerd`), because a container's environment is written there.
By default the volume is a file, `/agentrq-rp-pro.img`, sized at 40% of the
free space (10G to 200G; `--volume-size`). `--volume-device` uses a disk
instead, and erases it. Off the volume there is only what opens it:
`/etc/agentrq-rp-pro/volume.conf` (no secret) and the keyfile.

It unlocks at boot without a prompt, in one of two ways:

| Unlock | How | Protects against | Does not protect against |
|---|---|---|---|
| **TPM2**, on a server with a TPM | bound to PCR 7, the Secure Boot state | a copied volume, a stolen disk | someone who boots this server, or reads its memory while it runs |
| **keyfile**, otherwise | 4 KiB in `/etc/agentrq-rp-pro/keys/volume.key`, root's alone | a copied volume file, or a backup of it | a stolen disk: the keyfile is on it too |

A recovery passphrase is enrolled as well. setup.sh prints it once and stores
it nowhere.

Two units handle the boot. `agentrq-rp-pro-volume` unlocks the volume, checks
it, mounts it, and binds Docker's state onto it. `agentrq-rp-pro` then starts
the containers. Docker and containerd `Require` the volume unit, and refuse to
start unless their state is the volume's, so no container ever runs on the
bare disk.

### Recovery

If the TPM refuses (after a firmware or Secure Boot change) or the keyfile is
lost, nothing starts. Open the volume with the recovery passphrase and start
the server:

```sh
sudo cryptsetup open /agentrq-rp-pro.img agentrq-rp-pro   # asks for the passphrase
sudo systemctl start agentrq-rp-pro
```

Then enrol a new key, so the next boot needs no passphrase:

```sh
# TPM2
sudo systemd-cryptenroll --wipe-slot=tpm2 --tpm2-device=auto --tpm2-pcrs=7 /agentrq-rp-pro.img
# keyfile
sudo sh -c 'head -c 4096 /dev/urandom >/etc/agentrq-rp-pro/keys/volume.key && chmod 0400 /etc/agentrq-rp-pro/keys/volume.key'
sudo cryptsetup luksAddKey /agentrq-rp-pro.img /etc/agentrq-rp-pro/keys/volume.key
```

## Files

| Where | What |
|---|---|
| `/srv/agentrq-rp-pro/deploy/` | the compose project: `compose.yaml`, `.env`, `rp.env` (the proxy's), `pro.env` (agentrq-pro's), `cert.env` (the renewer's), `postgres.env`, `setup.env` (your answers), `secrets.env` (the secrets setup.sh made), `licence.key`, `pg/`, `pgbouncer/`, `ctl.sh` |
| `/srv/agentrq-rp-pro/data/postgres` | the database |
| `/usr/local/sbin/agentrq-rp-pro` | `ctl.sh` |
| `/usr/local/sbin/agentrq-rp-pro-volume` | opens and closes the volume (`volume.sh`) |
| `/etc/agentrq-rp-pro/` | `volume.conf`, `keys/volume.key` |

Keep a copy of `secrets.env` somewhere safe. `WORKSPACE_TOKEN_KEY` encrypts
agentrq's settings in the database, so a database restored without it cannot
be read. To run an existing database under this kit, give its secrets with
`--import-secrets FILE` (`JWT_SECRET`, `WORKSPACE_TOKEN_KEY`,
`ROOT_ACCESS_TOKEN`, `PROMETHEUS_TOKEN`).

## Tests

- `test/render-test.sh` runs setup.sh `--render` in every layout, as any
  user, and checks the files it writes and the answers it refuses. Where
  Docker's compose plugin is installed, it also checks that compose reads
  each result. CI runs it on every pull request, with shellcheck.
- `test/e2e.sh` runs everything end to end on two servers booted as servers
  boot (systemd, in privileged containers), with a MinIO bucket and Pebble,
  Let's Encrypt's test CA. It checks:
  - setup.sh itself, with its packages, the volume and Docker's state on it;
  - the certificate issued and served, and agentrq-pro's ports unreachable;
  - a reboot, and Docker refusing to start without the keyfile;
  - the follower copying and streaming over TLS, and a failover by
    `promote`.

  It needs an agentrq-rp-pro image and a licence key that image accepts:

  ```sh
  E2E_IMAGE=docker.io/agentrq/agentrq-rp-pro:latest E2E_LICENCE_FILE=./rppro.test.key deploy/test/e2e.sh
  ```

TPM2 unlocking is written but untested: the test servers have no TPM.
