package cmd

import (
	"os/exec"
	"runtime"
	"time"
)

// LoginTimeout bounds how long the client waits for the browser. Long enough
// to sign in, find a passkey and read the page; short enough that a forgotten
// terminal does not hold a port for the afternoon.
const LoginTimeout = 5 * time.Minute

// OpenBrowser asks the desktop to open a URL. Detached from the command's
// context on purpose: the browser should outlive the command that opened it.
func OpenBrowser(target string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		command = exec.Command("open", target)
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	default:
		command = exec.Command("xdg-open", target)
	}
	return command.Start()
}
