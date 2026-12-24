package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestPowerPolicy(t *testing.T) {
	for _, tt := range []struct {
		name, override, probe string
		ran, failed           bool
	}{
		{"battery", "", "exit 1", false, false},
		{"plugged", "0", "exit 0", true, false},
		{"override", "1", "exit 1", true, false},
		{"unknown", "", "exit 2", false, true},
		{"invalid", "yes", "exit 0", false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := t.TempDir()
			t.Setenv("WARMYAY_ON_BATTERY", tt.override)
			t.Setenv("PATH", d)
			if err := os.WriteFile(filepath.Join(d, "systemd-ac-power"), []byte("#!/bin/sh\n"+tt.probe), 0755); err != nil {
				t.Fatal(err)
			}
			err := supervise(context.Background(), exec.Command("/usr/bin/touch", d+"/ran"), time.Second)
			if (err != nil) != tt.failed {
				t.Fatal(err)
			}
			if _, e := os.Stat(d + "/ran"); (e == nil) != tt.ran {
				t.Fatalf("ran = %v", e == nil)
			}
		})
	}
}

func TestUnplug(t *testing.T) {
	d := t.TempDir()
	t.Setenv("PATH", d)
	t.Setenv("WARMYAY_ON_BATTERY", "")
	t.Setenv("STARTED", d+"/started")
	if err := os.WriteFile(d+"/systemd-ac-power", []byte("#!/bin/sh\n[ ! -e \"$STARTED\" ]"), 0755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.Command("/bin/sh", "-c", `: > "$STARTED"; exec /usr/bin/sleep 30`)
	if err := supervise(ctx, cmd, 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if cmd.ProcessState == nil || cmd.ProcessState.Success() {
		t.Fatal("job did not stop on unplug")
	}
}

func TestCacheLock(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	f, err := cacheLock(syscall.LOCK_EX)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err = cacheLock(syscall.LOCK_SH); err == nil {
		t.Fatal("foreground could race with build")
	}
}

func TestRepo(t *testing.T) {
	d := t.TempDir()
	t.Setenv("PATH", d+":"+os.Getenv("PATH"))
	t.Setenv("TEST_ROOT", d)
	write := func(name, data string) {
		t.Helper()
		path := filepath.Join(d, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write("pacman-conf", "#!/bin/sh\necho \"$TEST_ROOT/live\"\n")
	write("pacman", `#!/bin/sh
set -eu
[ "$*" = "-Syuw --noconfirm --dbpath $TEST_ROOT/private --logfile /dev/null" ]
[ -f "$TEST_ROOT/private/local/sample-1-1/desc" ]
if [ -n "${WARMYAY_TEST_ARCHIVE:-}" ]; then
  exec fakeroot -- /usr/bin/pacman --config "$TEST_ROOT/pacman.conf" "$@"
fi
`)
	write("live/local/sample-1-1/desc", "%NAME%\nsample\n\n%VERSION%\n1-1\n\n%DESC%\nfixture\n\n")
	write("live/local/sample-1-1/files", "%FILES%\nusr/share/sample/version\n\n")
	write("live/local/ALPM_DB_VERSION", "9\n")
	archive := os.Getenv("WARMYAY_TEST_ARCHIVE")
	if archive != "" {
		if err := os.MkdirAll(d+"/cache", 0755); err != nil {
			t.Fatal(err)
		}
		write("pacman.conf", "[options]\nArchitecture = auto\nCacheDir = "+d+"/cache\nSigLevel = Never\n[test]\nServer = file://"+filepath.Dir(archive)+"\n")
	}
	for range 2 {
		if err := warmRepo(d + "/private"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(d + "/live/sync"); !os.IsNotExist(err) {
		t.Fatal("refreshed live sync database")
	}
	if _, err := os.Stat(d + "/live/local/sample-1-1/desc"); err != nil {
		t.Fatal(err)
	}
	if archive != "" {
		if _, err := os.Stat(d + "/cache/" + filepath.Base(archive)); err != nil {
			t.Fatal(err)
		}
	}
}
