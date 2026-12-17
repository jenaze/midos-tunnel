#!/usr/bin/env bash
set -euo pipefail
version=${VERSION#v}
[[ "$version" == 0.0.0-preview || "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
for f in install.sh uninstall.sh Midos-tunnel.sh; do bash -n "$f"; done
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
mkdir -p "$work/out" dist
cp install.sh uninstall.sh Midos-tunnel.sh LICENSE "$work/out/"
printf '%s\n' "$version" > "$work/out/midos-tunnel.version"
for arch in amd64 arm64; do
  asset=midos-tunnel
  if [[ $arch == arm64 ]]; then asset+=-arm64; fi
  (cd core && CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$work/out/$asset" .)
  (cd "$work/out" && sha256sum "$asset" > "$asset.sha256")
done
"$work/out/midos-tunnel" -version 2>&1 | grep -F "$version"
(
  cd "$work/out"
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
  sha256sum * > ../manifest.tmp
  mv ../manifest.tmp SHA256SUMS
  tar czf ../bundle.tar.gz --transform="s,^,midos-$version/," *
  mkdir ../check
  tar xzf ../bundle.tar.gz -C ../check
  (cd "../check/midos-$version" && sha256sum -c SHA256SUMS && bash -n setup.sh)
  mv ../bundle.tar.gz "midos-$version-linux.tar.gz"
  sha256sum "midos-$version-linux.tar.gz" > "midos-$version-linux.tar.gz.sha256"
)
cp -p "$work"/out/* dist/
