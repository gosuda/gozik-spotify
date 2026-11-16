#!/bin/bash
set -euo pipefail

UNIT_NAME="gozik-spotify.service"
UNIT_PATH="${HOME}/.config/systemd/user/${UNIT_NAME}"

env -u LD_LIBRARY_PATH -u LD_PRELOAD systemctl --user disable --now "${UNIT_NAME}" >/dev/null 2>&1 || true
rm -f "${UNIT_PATH}"
env -u LD_LIBRARY_PATH -u LD_PRELOAD systemctl --user daemon-reload >/dev/null 2>&1 || true
echo "gozik Spotify daemon unregistered."
