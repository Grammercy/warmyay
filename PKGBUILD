pkgname=warmyay
pkgver=0.2.0
pkgrel=1
pkgdesc='Arch package helper with scheduled downloads and AUR prebuilds'
arch=('x86_64' 'aarch64')
url='https://github.com/Grammercy/warmyay'
license=('GPL-3.0-or-later')
depends=('pacman>6.1' 'git' 'systemd')
makedepends=('go>=1.27' 'gettext')
optdepends=('sudo: privilege elevation' 'doas: privilege elevation')
provides=('yay=13.1.1')
conflicts=('yay' 'yay-bin' 'yay-git')
options=('!debug')

build() {
    cd "$startdir"
    go build -mod=readonly -trimpath -o "$srcdir/warmyay" .
    local upstream
    upstream=$(go list -m -f '{{.Dir}}' github.com/Jguer/yay/v13)
    install -Dm644 -t "$srcdir/completions" "$upstream"/completions/*
    install -m644 "$upstream/doc/yay.8" "$srcdir/"
    local file lang
    for file in "$upstream"/po/*.po; do
        lang=${file##*/}
        msgfmt -o "$srcdir/${lang%.po}.mo" "$file"
    done
}

check() {
    cd "$startdir"
    go test -mod=readonly . ./internal/...
    "$srcdir/warmyay" -V
}

package() {
    install -Dm755 warmyay "$pkgdir/usr/bin/warmyay"
    ln -s warmyay "$pkgdir/usr/bin/yay"
    install -Dm644 -t "$pkgdir/usr/lib/systemd/system" "$startdir"/systemd/warmyay-repo.*
    install -Dm644 -t "$pkgdir/usr/lib/systemd/user" "$startdir"/systemd/warmyay-aur.*
    install -Dm644 yay.8 "$pkgdir/usr/share/man/man8/yay.8"
    install -Dm644 completions/bash "$pkgdir/usr/share/bash-completion/completions/yay"
    install -Dm644 completions/fish "$pkgdir/usr/share/fish/vendor_completions.d/yay.fish"
    install -Dm644 completions/zsh "$pkgdir/usr/share/zsh/site-functions/_yay"
    local file
    for file in *.mo; do
        install -Dm644 "$file" "$pkgdir/usr/share/locale/${file%.mo}/LC_MESSAGES/yay.mo"
    done
}
