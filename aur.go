package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

type aurUpdate struct{ Name, Installed, Base, Available string }

var aurName = regexp.MustCompile(`^[a-zA-Z0-9@_+][a-zA-Z0-9@._+-]*$`)

func aurCommand(ctx context.Context, dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if name == "/proc/self/exe" {
		cmd.Args[0] = "warmyay-query"
	}
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "LC_ALL=C", "LANGUAGE=C", "GIT_TERMINAL_PROMPT=0")
	cmd.Env = append(cmd.Env, env...)
	if name == "makepkg" && args[len(args)-1] == "--noconfirm" {
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return "", cmd.Run()
	}
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var e *exec.ExitError
		if errors.As(err, &e) {
			// yay -Qu exits 1 without a diagnostic when its update list is empty.
			if args[0] == "-Qum" && e.ExitCode() == 1 && len(out) == 0 && len(e.Stderr) == 0 {
				return "", nil
			}
			return "", fmt.Errorf("%s %v: %w: %s", name, args, err, strings.TrimSpace(string(e.Stderr)))
		}
	}
	return strings.TrimSpace(string(out)), err
}

func warmAUR(ctx context.Context, query string) error {
	list, err := aurCommand(ctx, "", nil, query, "-Qum", "--aur", "--devel=false", "--color", "never")
	if err != nil || list == "" {
		return err
	}
	cfg, err := aurCommand(ctx, "", nil, query, "-Pg")
	if err != nil {
		return err
	}
	var c struct{ BuildDir, AURURL, MakepkgConf string }
	if err := json.Unmarshal([]byte(cfg), &c); err != nil {
		return err
	}
	if !filepath.IsAbs(c.BuildDir) || c.AURURL == "" {
		return errors.New("invalid yay buildDir or aururl")
	}
	installed := map[string]string{}
	args := []string{"-Sii", "--aur", "--color", "never", "--"}
	for _, line := range strings.Split(list, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 || !aurName.MatchString(f[0]) || f[2] != "->" {
			return fmt.Errorf("unexpected yay update: %q", line)
		}
		installed[f[0]] = f[1]
		args = append(args, f[0])
	}
	info, err := aurCommand(ctx, "", nil, query, args...)
	if err != nil {
		return err
	}
	seen := make(map[string]bool)
	var failures []error
	for _, record := range strings.Split(info, "\n\n") {
		var u aurUpdate
		for _, field := range strings.Split(record, "\n") {
			k, v, _ := strings.Cut(field, ":")
			switch strings.TrimSpace(k) {
			case "Name":
				u.Name = strings.TrimSpace(v)
			case "Package Base":
				u.Base = strings.TrimSpace(v)
			case "Version":
				u.Available = strings.TrimSpace(v)
			}
		}
		u.Installed = installed[u.Name]
		if u.Installed == "" || !aurName.MatchString(u.Base) || u.Available == "" {
			return fmt.Errorf("invalid yay metadata for %q", u.Name)
		}
		delete(installed, u.Name)
		if seen[u.Base] {
			continue
		}
		cmp, err := aurCommand(ctx, "", nil, "vercmp", u.Available, u.Installed)
		if err != nil {
			return err
		}
		if cmp != "1" {
			continue
		}
		seen[u.Base] = true
		url := strings.TrimRight(c.AURURL, "/") + "/" + u.Base + ".git"
		if err := warmAURBase(ctx, c.BuildDir, u.Base, url, c.MakepkgConf); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", u.Base, err))
		}
	}
	if len(installed) > 0 {
		failures = append(failures, fmt.Errorf("missing AUR metadata for %v", installed))
	}
	return errors.Join(failures...)
}

func warmAURBase(ctx context.Context, root, base, url, conf string) error {
	dir := filepath.Join(root, base)
	git := func(args ...string) (string, error) { return aurCommand(ctx, dir, nil, "git", args...) }
	s, err := os.Lstat(dir)
	switch {
	case os.IsNotExist(err):
		if err := os.MkdirAll(root, 0755); err != nil {
			return err
		}
		stage, err := os.MkdirTemp(root, ".warmyay-clone-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stage)
		if _, err := aurCommand(ctx, root, nil, "git", "clone", "--", url, stage); err != nil {
			return err
		}
		if err := os.Rename(stage, dir); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if !s.IsDir() {
			return fmt.Errorf("invalid checkout %s", dir)
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			return err
		}
		origin, err := git("config", "--get", "remote.origin.url")
		if err != nil || origin != url {
			return fmt.Errorf("unexpected origin in %s", dir)
		}
		status, err := git("status", "--porcelain", "--untracked-files=no")
		if err != nil {
			return err
		}
		if status != "" {
			return fmt.Errorf("local changes in %s", dir)
		}
		if _, err := git("fetch", "origin", "HEAD"); err != nil {
			return err
		}
		if _, err := git("merge-base", "--is-ancestor", "HEAD", "FETCH_HEAD"); err != nil {
			return fmt.Errorf("local history in %s: %w", dir, err)
		}
		if _, err := git("merge", "--ff-only", "--no-autostash", "--no-overwrite-ignore", "FETCH_HEAD"); err != nil {
			return err
		}
	}
	var args []string
	if conf != "" {
		args = []string{"--config", conf}
	}
	list, err := aurCommand(ctx, dir, nil, "makepkg", append(args, "--packagelist")...)
	if err != nil {
		return err
	}
	if list == "" {
		return errors.New("makepkg listed no package archives")
	}
	paths := strings.Split(list, "\n")
	missing := false
	for _, name := range paths {
		if !filepath.IsAbs(name) || filepath.Dir(name) != filepath.Dir(paths[0]) {
			return fmt.Errorf("unexpected package destination %q", name)
		}
		s, err := os.Lstat(name)
		if os.IsNotExist(err) {
			missing = true
			continue
		}
		if err != nil {
			return err
		}
		if !s.Mode().IsRegular() || s.Size() == 0 {
			return fmt.Errorf("invalid package archive %s", name)
		}
	}
	if !missing {
		fmt.Println(base, "already cached")
		return nil
	}
	stage, err := os.MkdirTemp(filepath.Dir(paths[0]), ".warmyay-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	// makepkg may create convenience symlinks in its working directory.
	// An isolated checkout keeps those and pkgver() edits out of yay's tree.
	work := filepath.Join(stage, "build")
	if _, err := git("clone", "--local", "--", dir, work); err != nil {
		return err
	}
	env := []string{"PKGDEST=" + stage, "SRCDEST=" + dir}
	if _, err := aurCommand(ctx, work, env, "makepkg", append(args, "--noconfirm")...); err != nil {
		return err
	}
	for _, name := range paths {
		built := filepath.Join(stage, filepath.Base(name))
		if st, err := os.Lstat(built); err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			return fmt.Errorf("missing or invalid build output %s", built)
		}
	}
	for _, name := range paths {
		built := filepath.Join(stage, filepath.Base(name))
		if err := os.Link(built, name); err != nil && !os.IsExist(err) {
			return err
		}
	}
	return nil
}
