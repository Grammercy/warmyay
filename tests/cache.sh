#!/usr/bin/env bash
set -euo pipefail
bin=$PWD/warmyay
export FIXTURE=$(mktemp -d)
trap 'rm -rf "$FIXTURE"' EXIT
cd "$FIXTURE"
export PATH="$FIXTURE:$PATH"
export GOCACHE=$(go env GOCACHE)
export LC_ALL=C
export XDG_CACHE_HOME=$FIXTURE/cache XDG_CONFIG_HOME=$FIXTURE/config
export WARMYAY_ON_BATTERY=1
git init -q sample.git
cat >sample.git/PKGBUILD <<'RECIPE'
pkgname=sample
pkgver=2
pkgrel=1
arch=(any)
license=(MIT)
options=(!debug)
package() {
 mkdir -p "$pkgdir/usr/share/sample"
 echo "$pkgver" > "$pkgdir/usr/share/sample/version"
 echo "$pkgver" >> "$FIXTURE/builds"
}
RECIPE
cat >yay <<'STUB'
#!/bin/sh
case "$1" in
-Qum) echo "sample 1-1 -> $VERSION-1";;
-Pg) printf '{"buildDir":"%s/cache/yay","aururl":"%s"}\n' "$FIXTURE" "$FIXTURE";;
-Sii) printf 'Name : sample\nVersion : %s-1\nPackage Base : sample\n' "$VERSION";;
*) exit 2;;
esac
STUB
chmod +x yay
for VERSION in 2 3; do
 export VERSION
 sed -i "s/^pkgver=.*/pkgver=$VERSION/" sample.git/PKGBUILD
 (cd sample.git && makepkg --printsrcinfo >.SRCINFO && git add . && git -c user.name=test -c user.email=test@example.org commit -qm "$VERSION")
 (cd "$(dirname "$bin")" && WARMYAY_LOCAL_BUILD=1 go test -run "^TestLocalBuild$" -count=1 .)
 (cd "$(dirname "$bin")" && WARMYAY_LOCAL_BUILD=1 go test -run "^TestLocalBuild$" -count=1 .)
 archive=$(cd cache/yay/sample && makepkg --packagelist)
 test "$(pacman -Qp "$archive")" = "sample $VERSION-1"
 test "$(bsdtar -xOf "$archive" usr/share/sample/version)" = "$VERSION"
 "$bin" -B --noconfirm "$FIXTURE/cache/yay/sample" 2>&1 | tee "$FIXTURE/result"
 grep -q "already made" "$FIXTURE/result"
done
diff <(printf '2\n3\n') builds
repo-add "$(dirname "$archive")/test.db.tar.gz" "$archive"
cd "$(dirname "$bin")"
WARMYAY_TEST_ARCHIVE="$archive" go test -count=1 -run '^TestRepo$' -v .
