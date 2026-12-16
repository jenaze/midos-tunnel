#!/usr/bin/env bash
set -euo pipefail
version=${VERSION#v}
[[ "$version" == 0.0.0-preview || "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
for f in install.sh uninstall.sh Midos-tunnel.sh; do bash -n "$f"; done
mkdir -p dist
cp install.sh uninstall.sh Midos-tunnel.sh LICENSE dist/
printf '%s\n' "$version" > dist/midos-tunnel.version
for arch in amd64 arm64; do
  asset=midos-tunnel
  if [[ $arch == arm64 ]]; then asset+=-arm64; fi
  (cd core && CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$version" -o "../dist/$asset" .)
  (cd dist && sha256sum "$asset" > "$asset.sha256")
done
dist/midos-tunnel -version 2>&1 | grep -F "$version"
(
  cd dist
  sha256sum * > ../manifest.tmp
  mv ../manifest.tmp SHA256SUMS
  cat > setup.sh <<'SETUP'
#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
sha256sum -c SHA256SUMS
export MIDOS_BUNDLE="$PWD"
exec bash ./install.sh
SETUP
  bash -n setup.sh
  chmod +x setup.sh
  tar czf ../bundle.tar.gz --transform="s,^,midos-$version/," *
  tar tzf ../bundle.tar.gz | grep -Fx "midos-$version/setup.sh"
  mv ../bundle.tar.gz "midos-$version-linux.tar.gz"
  sha256sum "midos-$version-linux.tar.gz" > "midos-$version-linux.tar.gz.sha256"
)
