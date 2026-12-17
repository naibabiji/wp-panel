//go:build !linux

package executor

func ensureMigrationParents(string, string) error { return nil }
