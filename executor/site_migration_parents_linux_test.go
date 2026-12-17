package executor

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestMigrationSharedDirectoryTraversal(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "wwwroot")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "private")
	if err := os.WriteFile(file, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []os.FileMode{0700, 0750, 0755, 0711} {
		if err := os.Chmod(dir, mode); err != nil {
			t.Fatal(err)
		}
		fd, err := openMigrationParent(unix.AT_FDCWD, dir, uint32(os.Getuid()))
		if err != nil {
			t.Fatal(err)
		}
		unix.Close(fd)
		if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != mode|0111 {
			t.Fatalf("parent %v %v", st, err)
		}
		if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0600 {
			t.Fatal("changed private file")
		}
	}
	link := filepath.Join(parent, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if fd, err := openMigrationParent(unix.AT_FDCWD, link, uint32(os.Getuid())); err == nil {
		unix.Close(fd)
		t.Fatal("followed symlink")
	}
	if err := ensureMigrationParents(dir, link); err != nil {
		t.Fatal("custom paths must be skipped")
	}
}
