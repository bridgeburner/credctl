//go:build unix

package cli

import "syscall"

func execProcess(command string, argv []string, env []string) error {
	return syscall.Exec(command, argv, env)
}
