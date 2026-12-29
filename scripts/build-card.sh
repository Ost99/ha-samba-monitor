#!/usr/bin/env bash
# Build the HACS card with its licenses. Requires npm ci in card/.
set -euo pipefail
cd "$(dirname "$0")/.."

npm --prefix card run build
{
    printf '\n/*!\n'
    cat LICENSE card/node_modules/lit/LICENSE
    printf '\n*/\n'
} >> card/dist/samba-monitor-card.js
