#!/usr/bin/env bash
# Build a matched set of HACS and Linux assets. Requires npm ci in card/.
set -euo pipefail
cd "$(dirname "$0")/.."
tag=${1:?expected vMAJOR.MINOR.PATCH or vMAJOR.MINOR.PATCH-rc.1}
if [[ ! $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9]+(\.[A-Za-z0-9]+)*)?$ ]]; then
    echo "Invalid release tag" >&2
    exit 1
fi
version=${tag#v}
# Debian sorts a tilde before the stable version.
version=${version/-/\~}
dpkg --validate-version "$version"
out=release/$tag
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$out"

npm --prefix card run build
card=samba-monitor-card.js
cp "card/dist/$card" "$out/$card"
{
    printf '\n/*!\n'
    cat LICENSE card/node_modules/lit/LICENSE
    printf '\n*/\n'
} >> "$out/$card"

go mod download
{
    cat LICENSE
    cat "$(go list -m -f '{{.Dir}}' github.com/BurntSushi/toml)/COPYING"
    for module in github.com/eclipse/paho.mqtt.golang github.com/gorilla/websocket golang.org/x/net golang.org/x/sync; do
        dir=$(go list -m -f '{{.Dir}}' "$module")
        printf '\n%s\n' "$module"
        cat "$dir/LICENSE"
        if [[ -f $dir/edl-v10 ]]; then
            cat "$dir/edl-v10" "$dir/NOTICE.md"
        fi
    done
} > "$tmp/copyright"

for arch in amd64 arm64; do
    root="$tmp/$arch"
    doc="$root/usr/share/doc/samba-monitor"
    mkdir -p "$root/DEBIAN" "$root/usr/bin" "$doc"
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -buildvcs=false \
        -ldflags="-s -w -X main.version=$tag" -o "$root/usr/bin/samba-monitor" ./cmd/samba-monitor
    install -m 644 "$tmp/copyright" docs/mqtt.md "$doc/"
    install -Dm644 deploy/samba-monitor.service "$root/usr/lib/systemd/system/samba-monitor.service"
    install -Dm640 deploy/config.example.toml "$root/etc/samba-monitor/config.toml"
    echo /etc/samba-monitor/config.toml > "$root/DEBIAN/conffiles"
    install -m755 deploy/debian/{postinst,prerm,postrm} "$root/DEBIAN/"
    mkdir -p "$root/usr/share/man/man1"
    gzip -n -9 -c deploy/samba-monitor.1 > "$root/usr/share/man/man1/samba-monitor.1.gz"
    cat > "$root/DEBIAN/control" <<CONTROL
Package: samba-monitor
Version: $version
Architecture: $arch
Section: net
Priority: optional
Maintainer: Ost99 <Ost99@users.noreply.github.com>
Homepage: https://github.com/Ost99/ha-samba-monitor
Depends: samba, ca-certificates, init-system-helpers
Description: Read-only Samba activity monitor for Home Assistant
 Collects Samba sessions, open handles and Linux TCP counters.
 Supports local JSON output and optional MQTT discovery.
CONTROL
    dpkg-deb --root-owner-group --build "$root" "$out/samba-monitor_${version}_${arch}.deb"
    tar -czf "$out/samba-monitor-linux-$arch.tar.gz" -C "$root/usr/bin" samba-monitor -C "$doc" copyright mqtt.md
done
(
    cd "$out"
    sha256sum "$card" samba-monitor-linux-{amd64,arm64}.tar.gz \
        "samba-monitor_${version}_"{amd64,arm64}.deb > checksums.txt
)
scripts/check-release.sh "$tag"
