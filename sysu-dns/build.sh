#!/bin/sh
# Build with the OpenWrt 25.12 SDK host apk tool and Go.
set -eu
cd "$(dirname "$0")"
sdk=${SDK:?Set SDK to the OpenWrt build tree}
out=${OUT:-"$(pwd)/../dist/sysu-dns"}
mkdir -p "$out"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
root=$stage/root
cp -R root "$root"
mkdir -p "$root/usr/bin" "$root/usr/share/licenses/sysu-dns" "$root/lib/apk/packages"
if [ -n "${BINARY:-}" ]; then
	cp "$BINARY" "$root/usr/bin/sysu-dns"
else
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o "$root/usr/bin/sysu-dns" .
fi
if [ -n "${RULES:-}" ]; then
	cp -R "$RULES" "$root/usr/share/sysu-dns/rules"
else
	python3 rules.py "$root/usr/share/sysu-dns/rules"
fi
cp ../LICENSE "$root/usr/share/licenses/sysu-dns/"
find "$root" -type d -exec chmod 755 {} +
find "$root" -type f -exec chmod 644 {} +
chmod 755 "$root/usr/bin/sysu-dns" "$root/etc/init.d/sysu-dns" "$root/usr/share/sysu-dns/"*.rb "$root/usr/share/sysu-dns/firewall" "$root/usr/share/sysu-dns/overwrite"
pkg=sysu-dns
meta=$root/lib/apk/packages/$pkg
echo '/etc/config/sysu-dns' > "$meta.conffiles"
(cd "$root" && sha256sum etc/config/sysu-dns | awk '{print "/" $2 " " $1}') > "$meta.conffiles_static"
(cd "$root" && find . -type f | cut -c2- | sort) > "$meta.list"
cat > "$stage/post" <<'SH'
#!/bin/sh
[ -z "$IPKG_INSTROOT" ] || exit 0
/etc/init.d/sysu-dns enable
/etc/init.d/rpcd reload
/etc/init.d/sysu-dns restart
# 本包更新了 OpenClash 覆写钩子，丢弃快速启动记录以便下次启动重建配置。
rm -f /tmp/openclash.change
SH
cat > "$stage/pre" <<'SH'
#!/bin/sh
[ -z "$IPKG_INSTROOT" ] || exit 0
/etc/init.d/sysu-dns stop
/etc/init.d/sysu-dns disable
SH
chmod 755 "$stage/post" "$stage/pre"
"$sdk/staging_dir/host/bin/fakeroot" -- "$sdk/staging_dir/host/bin/apk" mkpkg \
 --info name:sysu-dns --info version:0.1.0-r1 --info arch:x86_64 \
 --info license:GPL-3.0-only --info description:'SYSU DNS policy for OpenClash with LuCI' \
 --info depends:'ca-bundle curl flock luci-base luci-app-openclash nftables-json ruby-yaml' \
 --script post-install:"$stage/post" --script post-upgrade:"$stage/post" --script pre-deinstall:"$stage/pre" \
 --files "$root" --output "$out/sysu-dns-0.1.0-r1-x86_64.apk"
