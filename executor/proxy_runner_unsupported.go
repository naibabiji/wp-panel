//go:build !linux

package executor

import (
	"os"
	"time"
)

type appIdentity struct{ UID uint32 }
type appProgram struct {
	identity appIdentity
	dir      *os.File
}

func inspectApp(managementHint) (*appProgram, error)                 { return nil, errAppUnsafe }
func (*appProgram) run(managementHint, string, time.Duration) string { return "failed" }

func (*appProgram) close() {}

func approvalUID(string) (uint32, error) { return 0, errAppUnsafe }
