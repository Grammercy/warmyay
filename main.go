package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Grammercy/warmyay/internal/cli"
)

func main() {
	if os.Args[0] == "warmyay-query" {
		cli.Run()
		return
	}
	if err := run(os.Args[1:]); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			if status := exit.Sys().(syscall.WaitStatus); status.Signaled() {
				os.Exit(128 + int(status.Signal()))
			}
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "warmyay:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 && args[0] == "preload" {
		if len(args) != 2 || (args[1] != "aur" && args[1] != "repo") {
			return errors.New("usage: warmyay preload aur|repo")
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if args[1] == "repo" {
			if os.Geteuid() != 0 {
				return errors.New("use sudo systemctl start warmyay-repo.service")
			}
			return supervise(ctx, exec.Command("/proc/self/exe", "repo-worker"), 5*time.Second)
		}
		if os.Geteuid() == 0 {
			return errors.New("run AUR builds as a regular user")
		}
		return supervise(ctx, exec.Command("/proc/self/exe", "aur-worker"), 5*time.Second)
	}
	if len(args) == 1 && args[0] == "repo-worker" {
		if os.Geteuid() != 0 {
			return errors.New("repository downloads require root")
		}
		return warmRepo("/var/lib/warmyay")
	}
	if len(args) == 1 && args[0] == "aur-worker" {
		if os.Geteuid() == 0 {
			return errors.New("refusing root AUR build")
		}
		lock, err := cacheLock(syscall.LOCK_EX)
		if err != nil {
			return err
		}
		defer lock.Close()
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return warmAUR(ctx, "/proc/self/exe")
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("warmyay preload aur|repo   Prepare updates without installing\nUse standard yay options below.")
	}
	lock, err := cacheLock(syscall.LOCK_SH)
	if err != nil {
		return err
	}
	defer lock.Close()
	cli.Run()
	return nil
}

func cacheLock(mode int) (*os.File, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(cache, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(cache, "warmyay.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), mode|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("cache busy (stop a background build with systemctl --user stop warmyay-aur.service): %w", err)
	}
	return f, nil
}

func onAC() (bool, error) {
	err := exec.Command("systemd-ac-power").Run()
	var e *exec.ExitError
	if errors.As(err, &e) && e.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

func supervise(ctx context.Context, cmd *exec.Cmd, interval time.Duration) error {
	var ticks <-chan time.Time
	switch os.Getenv("WARMYAY_ON_BATTERY") {
	case "1":
	case "", "0":
		ok, err := onAC()
		if err != nil {
			return err
		}
		if !ok {
			fmt.Println("On battery, skipping preload.")
			return nil
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		ticks = ticker.C
	default:
		return errors.New("WARMYAY_ON_BATTERY must be 0 or 1")
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		var err error
		select {
		case err = <-done:
			return err
		case <-ctx.Done():
			err = ctx.Err()
		case <-ticks:
			var ok bool
			ok, err = onAC()
			if ok {
				continue
			}
			fmt.Println("Lost AC power or power status, stopping preload.")
		}
		syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
		}
		return err
	}
}

func warmRepo(db string) error {
	if err := os.MkdirAll(db, 0755); err != nil {
		return err
	}
	lock, err := os.Open(db)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	out, err := exec.Command("pacman-conf", "DBPath").Output()
	if err != nil {
		return err
	}
	local := filepath.Join(strings.TrimSpace(string(out)), "local")
	if !filepath.IsAbs(local) || local == db+"/local" {
		return errors.New("invalid pacman database path")
	}
	link := db + "/local"
	if err = os.Symlink(local, link); os.IsExist(err) {
		if dest, e := os.Readlink(link); e != nil || dest != local {
			return fmt.Errorf("check stale link %s", link)
		}
	} else if err != nil {
		return err
	}
	if err = os.Remove(filepath.Join(db, "db.lck")); err != nil && !os.IsNotExist(err) {
		return err
	}
	cmd := exec.Command("pacman", "-Syuw", "--noconfirm", "--dbpath", db, "--logfile", "/dev/null")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
