#!/bin/sh
# Copyright 2026 Contextual, Inc. https://agentrq.com
# This notice may not be modified or removed.
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

# Prints the agentrq release, vX.Y.Z, that the agentrq submodule pins, and
# fails when it pins a commit no release tags: main only ever ships a
# release. Reads agentrq's tags from its remote, so it needs no fetch.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
url=$(git -C "$root" config -f .gitmodules submodule.agentrq.url)
sha=$(git -C "$root/agentrq" rev-parse HEAD)

# A tag points at its commit, or, annotated, peels to it (^{}).
tag=$(git ls-remote --tags "$url" 'v*' |
	awk -v sha="$sha" '$1 == sha { ref = $2; sub(/^refs\/tags\//, "", ref); sub(/\^\{\}$/, "", ref); print ref }' |
	grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -n 1 || true)

if [ -z "$tag" ]; then
	echo "agentrq is pinned at $sha, which no agentrq release tags: pin a vX.Y.Z tag" >&2
	exit 1
fi
echo "$tag"
