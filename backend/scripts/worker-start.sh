#!/bin/sh
set -e

# Pre-pull compiler images in parallel for faster startup.
# The worker prints the exact image list from the shared compiler catalog, so
# versioned GCC/Clang entries stay in sync with runtime behavior.
IMAGES="$(
  /usr/local/bin/compiler-worker --print-images
)"
IMAGES="$IMAGES nixos/nix"

echo "[worker-start] pre-pulling compiler images in parallel…"
for img in $IMAGES; do
  docker pull "$img" &
done
wait
echo "[worker-start] pre-pull done — handing off to compiler-worker"

exec /usr/local/bin/compiler-worker
