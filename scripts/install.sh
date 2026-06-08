#!/usr/bin/env bash
set -e

echo "Installing Guardian MVP..."

if ! findmnt -n -o FSTYPE / | grep -q btrfs; then
  echo "Guardian requires Btrfs."
  exit 1
fi

mkdir -p /var/lib/guardian
chmod 755 /var/lib/guardian

echo "Building..."
go build -o /usr/local/bin/guardian ./cmd/guardian

echo "Done."
