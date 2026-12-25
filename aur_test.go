package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWarmAUR(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s %v", args, out, err)
		}
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, path), []byte(data), 0755); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "split.git")
	write("split.git/PKGBUILD", "pkgver=2\n")
	git("-C", "split.git", "add", "PKGBUILD")
	git("-C", "split.git", "-c", "user.name=Test", "-c", "user.email=t@example.test", "commit", "-qm", "recipe")
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("FIXTURE", dir)
	write("yay", `#!/bin/sh
case "$1" in
-Qum) case "$MODE" in empty) exit 1;; error) echo offline >&2; exit 1;; esac
printf 'one 1 -> 2 (1 day ago)\ntwo 1 -> 2\n' ;;
-Pg) printf '{"buildDir":"%s/cache","aururl":"%s"}\n' "$FIXTURE" "$FIXTURE";;
-Sii) printf 'Name : one\nVersion : 2\nPackage Base : split\n\nName : two\nVersion : 2\nPackage Base : split\n';;
*) exit 9;;
esac`)
	write("vercmp", "#!/bin/sh\ncase \"$MODE\" in older) echo -1;; same) echo 0;; *) echo 1;; esac\n")
	write("makepkg", `#!/bin/sh
set -eu
case "$*" in
--packagelist) printf '%s\n' "$PWD/one-2-1-any.pkg.tar.zst" "$PWD/two-2-1-any.pkg.tar.zst";;
--noconfirm) echo build >> "$FIXTURE/log"
echo one > "$PKGDEST/one-2-1-any.pkg.tar.zst"
[ "$MODE" != fail ] || exit 2
echo two > "$PKGDEST/two-2-1-any.pkg.tar.zst";;
*) exit 8;;
esac`)
	run := func(mode string, wantErr bool) {
		t.Helper()
		t.Setenv("MODE", mode)
		if err := warmAUR(context.Background(), "yay"); (err != nil) != wantErr {
			t.Fatalf("%s: %v", mode, err)
		}
	}
	run("empty", false)
	run("error", true)
	run("older", false)
	run("same", false)
	if _, err := os.Stat(filepath.Join(dir, "cache")); !os.IsNotExist(err) {
		t.Fatal("warmed without a newer AUR version")
	}
	run("fail", true)
	archive := filepath.Join(dir, "cache/split/one-2-1-any.pkg.tar.zst")
	if _, err := os.Stat(archive); !os.IsNotExist(err) {
		t.Fatalf("published failed build: %v", err)
	}
	run("success", false)
	run("repeat", false)
	for _, pkg := range []string{"one", "two"} {
		b, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("cache/split/%s-2-1-any.pkg.tar.zst", pkg)))
		if err != nil || strings.TrimSpace(string(b)) != pkg {
			t.Fatalf("%s: %q, %v", pkg, b, err)
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "log"))
	if err != nil || string(b) != "build\nbuild\n" {
		t.Fatalf("builds: %q %v", b, err)
	}
	write("cache/split/PKGBUILD", "local edits\n")
	run("dirty", true)
	b, _ = os.ReadFile(filepath.Join(dir, "cache/split/PKGBUILD"))
	if string(b) != "local edits\n" {
		t.Fatal("local edits lost")
	}
}

func TestLocalBuild(t *testing.T) {
	if os.Getenv("WARMYAY_LOCAL_BUILD") != "1" {
		t.Skip("run make integration")
	}
	if err := warmAUR(context.Background(), "yay"); err != nil {
		t.Fatal(err)
	}
}
