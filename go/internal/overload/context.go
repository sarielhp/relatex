package overload

import (
	"context"
	"os/exec"
)

// CommandContext is exec.CommandContext after a look at the machine (Command).
func CommandContext(ctx context.Context, name string, arguments ...string) *exec.Cmd {
	check(momentRunning)
	return exec.CommandContext(ctx, name, arguments...)
}
