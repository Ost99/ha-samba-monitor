#!/usr/bin/env bash
# Validate the exact artifacts intended for upload. Run from the repository root.
set -euo pipefail

tag=${1:?expected release tag}
version=${tag#v}
version=${version/-/\~}
out=release/$tag
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

card=$(node -p "require('./hacs.json').filename")
test "$card" = samba-monitor-card.js
test -s "$out/$card"
node --input-type=module --check < "$out/$card"
grep -q 'samba-monitor-card' "$out/$card"
(cd "$out" && sha256sum --check checksums.txt)

for arch in amd64 arm64; do
    package="$out/samba-monitor_${version}_${arch}.deb"
    test "$(dpkg-deb -f "$package" Package)" = samba-monitor
    test "$(dpkg-deb -f "$package" Version)" = "$version"
    test "$(dpkg-deb -f "$package" Architecture)" = "$arch"
    root="$tmp/$arch"
    dpkg-deb -R "$package" "$root"
    config=/etc/samba-monitor/config.toml
    test "$(cat "$root/DEBIAN/conffiles")" = "$config"
    test "$(stat -c %a "$root$config")" = 640
    cmp deploy/config.example.toml "$root$config"
    cmp deploy/samba-monitor.service "$root/usr/lib/systemd/system/samba-monitor.service"
    gzip -dc "$root/usr/share/man/man1/samba-monitor.1.gz" | cmp deploy/samba-monitor.1 -
    for hook in postinst prerm postrm; do
        test -x "$root/DEBIAN/$hook"
        sh -n "$root/DEBIAN/$hook"
    done
    binary="$tmp/$arch/usr/bin/samba-monitor"
    test -x "$binary"
    test -s "$tmp/$arch/usr/share/doc/samba-monitor/copyright"
    go version -m "$binary" | grep -F "GOARCH=$arch"
    tar -xzf "$out/samba-monitor-linux-$arch.tar.gz" -C "$tmp/$arch"
    cmp "$binary" "$tmp/$arch/samba-monitor"
    if [[ $arch == "$(dpkg --print-architecture)" ]]; then
        sed -e 's|^broker = ""|broker = "ssl://broker.example:8883"|' -e 's/^# id =/id =/' "$root$config" > "$tmp/test.toml"
        "$binary" --check-config --config "$tmp/test.toml"
        test "$("$binary" --version)" = "samba-monitor $tag"
    fi
done
