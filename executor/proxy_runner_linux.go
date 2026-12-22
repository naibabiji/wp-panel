package executor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/naibabiji/wp-panel/config"
	"golang.org/x/sys/unix"
)

type appIdentity struct {
	UID, GID      uint32
	Groups        []uint32
	Home, Digest  string
	Device, Inode uint64
	Targets       []string
}

type appProgram struct {
	identity   appIdentity
	dir        *os.File
	script     []byte
	executable *os.File
	state      string
}

func approvalUID(name string) (uint32, error) { u, e := appUser(name); return u.UID, e }
func appUser(name string) (appIdentity, error) {
	var id appIdentity
	u, e := user.Lookup(name)
	if e != nil || u.Username != name || !filepath.IsAbs(u.HomeDir) {
		return id, errAppUnsafe
	}
	id.Home = u.HomeDir
	groups, e := u.GroupIds()
	if e != nil {
		return id, errAppUnsafe
	}
	for _, s := range append([]string{u.Uid, u.Gid}, groups...) {
		v, e := strconv.ParseUint(s, 10, 32)
		if e != nil || v == 4294967295 {
			return id, errAppUnsafe
		}
		id.Groups = append(id.Groups, uint32(v))
	}
	id.UID, id.GID, id.Groups = id.Groups[0], id.Groups[1], id.Groups[2:]
	slices.Sort(id.Groups)
	return id, nil
}

func (p *appProgram) close() {
	if p.executable != nil {
		p.executable.Close()
	}
	if p.dir != nil {
		p.dir.Close()
	}
}

// Open each component without following links. Do not read a fifo or device
// on behalf of the administrator. Pin the directory used by the child.
func inspectApp(m managementHint) (*appProgram, error) {
	if !m.valid() || m.User == "" {
		return nil, errAppUnsafe
	}
	id, e := appUser(m.User)
	if e != nil {
		return nil, e
	}
	if m.Directory == "" {
		return inspectManagedTarget(m, id)
	}
	switch m.Directory {
	case "/usr/bin", "/usr/sbin", "/bin", "/sbin", "/usr/local/bin", "/usr/local/sbin":
		return nil, errAppUnsafe
	}
	if filepath.Clean(m.Directory) != m.Directory || m.Directory == "/" {
		return nil, errAppUnsafe
	}
	fd, e := unix.Open("/", unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if e != nil {
		return nil, errAppUnsafe
	}
	defer func() {
		if fd >= 0 {
			unix.Close(fd)
		}
	}()
	var st unix.Stat_t
	for _, part := range strings.Split(m.Directory[1:], "/") {
		next, e := unix.Openat(fd, part, unix.O_NOFOLLOW|unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
		if e != nil {
			return nil, errAppUnsafe
		}
		unix.Close(fd)
		fd = next
		if unix.Fstat(fd, &st) != nil || st.Uid != 0 && st.Uid != id.UID || st.Mode&0022 != 0 && !(st.Uid == 0 && st.Mode&unix.S_ISVTX != 0 && id.UID != 0) {
			return nil, errAppUnsafe
		}
	}
	if st.Uid != id.UID || st.Mode&0022 != 0 {
		return nil, errAppUnsafe
	}
	id.Inode = st.Ino
	id.Device = uint64(st.Dev)
	name := m.Program
	direct := m.mode() == "executable"
	if !direct {
		name = m.Arguments[0]
	}
	src, e := unix.Openat(fd, name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if e != nil {
		return nil, errAppUnsafe
	}
	defer unix.Close(src)
	if unix.Fstat(src, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Mode&0022 != 0 || st.Mode&0400 == 0 || st.Uid != id.UID {
		return nil, errAppUnsafe
	}
	f, e := os.Open(fmt.Sprintf("/proc/self/fd/%d", src))
	if e != nil {
		return nil, errAppUnsafe
	}
	var entry *os.File
	defer func() {
		if entry == nil {
			f.Close()
		}
	}()
	var data []byte
	if direct {
		if st.Mode&0100 == 0 || st.Mode&06000 != 0 || st.Size <= 0 || st.Size > 128<<20 {
			return nil, errAppUnsafe
		}
		hash := sha256.New()
		n, e := io.Copy(hash, io.LimitReader(f, (128<<20)+1))
		if e != nil || n != st.Size {
			return nil, errAppUnsafe
		}
		id.Digest = fmt.Sprintf("%x", hash.Sum(nil))
		header := make([]byte, 128)
		nread, _ := f.ReadAt(header, 0)
		header = header[:nread]
		first, _, _ := strings.Cut(string(header), "\n")
		switch first {
		case "#!/bin/bash", "#!/usr/bin/bash", "#!/usr/bin/env bash":
			data, e = io.ReadAll(io.NewSectionReader(f, 0, (1<<20)+1))
			if e != nil || len(data) > 1<<20 || fmt.Sprintf("%x", sha256.Sum256(data)) != id.Digest {
				return nil, errAppUnsafe
			}
		default:
			if !bytes.HasPrefix(header, []byte("\x7fELF")) && !bytes.HasPrefix(header, []byte("#!")) {
				return nil, errAppUnsafe
			}
			if _, e = f.Seek(0, 0); e != nil {
				return nil, errAppUnsafe
			}
			entry = f
		}
	} else {
		data, e = io.ReadAll(io.LimitReader(f, 1<<20+1))
		if e != nil || len(data) == 0 || len(data) > 1<<20 || bytes.IndexByte(data, 0) >= 0 {
			return nil, errAppUnsafe
		}
		id.Digest = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	p := &appProgram{identity: id, dir: os.NewFile(uintptr(fd), m.Directory), script: data, executable: entry}
	fd = -1
	return p, nil
}

type appOutput struct {
	bytes.Buffer
	overflow bool
	limit    int
}

func (b *appOutput) Write(p []byte) (int, error) {
	if b.limit == 0 {
		b.limit = 16384
	}
	n := min(len(p), b.limit-b.Len())
	if n < len(p) {
		b.overflow = true
	}
	b.Buffer.Write(p[:n])
	return len(p), nil
}

// Avoid bytes.Buffer.ReadFrom bypassing the bound during io.Copy.
func (b *appOutput) ReadFrom(r io.Reader) (int64, error) { return io.Copy(struct{ io.Writer }{b}, r) }

func appResult(action, format string, output *appOutput, err error) string {
	var v struct {
		Success bool   `json:"success"`
		Status  string `json:"status"`
		Code    string `json:"code"`
	}
	valid := !output.overflow && config.ValidateJSONKeys(output.Bytes()) == nil && json.Unmarshal(output.Bytes(), &v) == nil
	if valid && !v.Success {
		switch v.Code {
		case "APP_BUSY":
			return "app_busy"
		case "RUNTIME_UNAVAILABLE":
			return "runtime"
		case "PERMISSION_DENIED":
			return "permission"
		case "INSTANCE_MISMATCH", "APP_NOT_INSTALLED":
			return "changed"
		case "CONFIG_INVALID", "ACTION_FAILED":
			return "failed"
		}
		if v.Code != "" {
			return "failed"
		}
	}
	if err != nil {
		return "failed"
	}
	if action != "status" {
		return "completed"
	}
	if format == "" && !output.overflow {
		switch strings.ToLower(strings.TrimSpace(output.String())) {
		case "running", "active", "运行中":
			return "running"
		case "stopped", "inactive", "已停止":
			return "stopped"
		case "degraded", "部分异常":
			return "degraded"
		}
	}
	if (format == "json-v1" || format == "") && valid && v.Success && v.Code == "" && slices.Contains([]string{"running", "stopped", "degraded"}, v.Status) {
		return v.Status
	}
	return "unknown"
}

func (p *appProgram) run(m managementHint, action string, limit time.Duration) string {
	if p.dir == nil {
		return p.runManagedTarget(m, action, limit)
	}
	if p.executable != nil {
		b, e := p.call("/proc/self/fd/3", m.Actions[action], p.executable, m.User, limit)
		return commandResult(action, m.Format, b, e)
	}
	// Execute only the inspected bytes. Preserve dirname "$0" for Bash.
	fd, e := unix.MemfdCreate("app-control", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if e != nil {
		return "failed"
	}
	f := os.NewFile(uintptr(fd), "script")
	defer f.Close()
	if m.mode() != "python" {
		name := m.Program
		if m.mode() == "bash" {
			name = m.Arguments[0]
		}
		if _, e = f.WriteString("BASH_ARGV0=" + name + "\n"); e != nil {
			return "failed"
		}
	}
	if _, e = f.Write(p.script); e != nil || f.Chmod(0444) != nil {
		return "failed"
	}
	if _, e = unix.FcntlInt(f.Fd(), unix.F_ADD_SEALS, unix.F_SEAL_WRITE|unix.F_SEAL_GROW|unix.F_SEAL_SHRINK|unix.F_SEAL_SEAL); e != nil {
		return "failed"
	}
	if _, e = f.Seek(0, 0); e != nil {
		return "failed"
	}
	program, args := "/usr/bin/bash", []string{"--noprofile", "--norc", "/proc/self/fd/3"}
	if m.mode() == "python" {
		program, args = m.Program, []string{"-B", "/proc/self/fd/3"}
	}
	b, e := p.call(program, append(args, m.Actions[action]...), f, m.User, limit)
	return commandResult(action, m.Format, b, e)
}

func commandResult(action, format string, b *appOutput, e error) string {
	if errors.Is(e, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(e, os.ErrPermission) {
		return "permission"
	}
	return appResult(action, format, b, e)
}

func (p *appProgram) call(program string, args []string, f *os.File, username string, limit time.Duration) (*appOutput, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	if f != nil {
		cmd.ExtraFiles = []*os.File{f}
	}
	cmd.Dir = "/"
	if p.dir != nil {
		cmd.Dir = fmt.Sprintf("/proc/self/fd/%d", p.dir.Fd())
	}
	id := p.identity
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + id.Home, "USER=" + username, "LOGNAME=" + username, "LANG=C.UTF-8"}
	if program == "/usr/bin/python3" {
		cmd.Env = append(cmd.Env, "PYTHONPATH=.")
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if os.Geteuid() == 0 {
		cmd.SysProcAttr.Credential = &syscall.Credential{Uid: id.UID, Gid: id.GID, Groups: id.Groups}
	} else if uint32(os.Geteuid()) != id.UID {
		return &appOutput{}, os.ErrPermission
	}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	var b appOutput
	if len(args) == 1 && args[0] == "jlist" {
		b.limit = 1 << 20
	}
	cmd.Stdout = &b
	err := cmd.Run()
	if ctx.Err() != nil || errors.Is(err, exec.ErrWaitDelay) {
		return &b, context.DeadlineExceeded
	}
	return &b, err
}
