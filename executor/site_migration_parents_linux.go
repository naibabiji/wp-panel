package executor

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// Open each component by descriptor. Never follow a link, change a custom
// path, or grant directory listing or write access.
func ensureMigrationParents(wwwRoot, wwwLogs string) error {
	if wwwRoot != "/www/wwwroot" && wwwLogs != "/www/wwwlogs" {
		return nil
	}
	fd, err := openMigrationParent(unix.AT_FDCWD, "/www", 0)
	if err != nil {
		return &migrationFailure{"parent_www", err}
	}
	defer unix.Close(fd)
	for _, p := range []struct{ path, name, code string }{{wwwRoot, "wwwroot", "parent_root"}, {wwwLogs, "wwwlogs", "parent_logs"}} {
		if p.path != "/www/"+p.name {
			continue
		}
		child, err := openMigrationParent(fd, p.name, 0)
		if err != nil {
			return &migrationFailure{p.code, err}
		}
		unix.Close(child)
	}
	return nil
}

func openMigrationParent(parent int, name string, owner uint32) (int, error) {
	fd, err := unix.Openat(parent, name, unix.O_DIRECTORY|unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return -1, fmt.Errorf("open %s: %w", name, err)
	}
	var st unix.Stat_t
	err = unix.Fstat(fd, &st)
	if err == nil && st.Mode&0111 == 0111 {
		return fd, nil
	}
	if err == nil && (st.Uid != owner || st.Mode&0022 != 0) {
		err = errors.New("unsafe shared directory owner or permissions")
	}
	if err == nil {
		// chmod changes the ACL mask. Do not expand named grants.
		_, err = unix.Fgetxattr(fd, "system.posix_acl_access", nil)
		if errors.Is(err, unix.ENODATA) || errors.Is(err, unix.ENOTSUP) {
			err = unix.Fchmod(fd, st.Mode&07777|0111)
		} else if err == nil {
			err = errors.New("custom access ACL")
		}
	}
	if err != nil {
		unix.Close(fd)
		return -1, fmt.Errorf("migration directory %s: %w", name, err)
	}
	return fd, nil
}
