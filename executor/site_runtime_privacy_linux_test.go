package executor

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPrivateRuntimeAccounts(t *testing.T) {
	if os.Geteuid() != 0 || os.Getenv("WPP_PRIVATE_ACCOUNT_TEST") != "1" {
		t.Skip("requires isolated container test accounts")
	}
	dir, err := os.MkdirTemp("", "private-runtime-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if os.Getenv("WPP_PRIVATE_FPM_TEST") == "1" {
		if err := protectSiteLogs("/tmp/logcheck", "wp_alpha"); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"wp_alpha", "php_beta"} {
		target := filepath.Join(dir, name)
		if err := os.Mkdir(target, 0755); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(target, "access.log")
		if err := os.WriteFile(file, []byte("test"), 0644); err != nil {
			t.Fatal(err)
		}
		active := filepath.Join(target, "php-error.log")
		if err := os.WriteFile(active, []byte("preserve"), 0644); err != nil {
			t.Fatal(err)
		}
		before, err := os.Stat(active)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := protectSiteLogs(target, name); err != nil {
				t.Fatal(err)
			}
		}
		after, err := os.Stat(active)
		if err != nil || !os.SameFile(before, after) || after.Mode().Perm() != 0660 {
			t.Fatal("unexpected PHP log replacement or mode", err)
		}
		if b, err := os.ReadFile(active); err != nil || string(b) != "preserve" {
			t.Fatal("log truncated", err)
		}
		for _, other := range []string{"wp_alpha", "php_beta"} {
			can := func(op, path string) bool {
				return exec.Command("runuser", "-u", other, "--", "test", op, path).Run() == nil
			}
			php := filepath.Join(target, "php-error.log")
			if can("-w", php) != (name == other) || can("-r", php) != (name == other) {
				t.Fatal("PHP log", name, other)
			}
			if can("-r", file) != (name == other) || can("-w", file) || can("-w", target) {
				t.Fatal(name, other)
			}
		}
	}
}

func TestPHPLogRejectsLinks(t *testing.T) {
	d := t.TempDir()
	file := filepath.Join(d, "other")
	if err := os.WriteFile(file, []byte("retain"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, link := range []func(string, string) error{os.Link, os.Symlink} {
		p := filepath.Join(d, "php-error.log")
		if err := link(file, p); err != nil {
			t.Fatal(err)
		}
		if preparePHPErrorLog(d, 123) == nil {
			t.Fatal("accepted link")
		}
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
}
