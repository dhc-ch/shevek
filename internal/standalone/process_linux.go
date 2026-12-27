package standalone

import "syscall"

// ownGroup keeps the terminal's Ctrl+C off PostgreSQL, which has to outlive
// the server's own shutdown, and stops it when the server is killed.
func ownGroup() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGINT}
}
