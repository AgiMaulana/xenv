package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
)

// hookTarget runs a user-provided shell command once per key, passing the
// key and its value through the child's environment. xenv itself never
// prints the value; the child's own stdout/stderr is passed through so the
// user can debug their command.
type hookTarget struct {
	command string
}

func newHookTarget(command string) *hookTarget {
	return &hookTarget{command: command}
}

func (h *hookTarget) Sync(vars map[string]string) error {
	// Iterate in sorted order so failures are reproducible.
	names := make([]string, 0, len(vars))
	for name := range vars {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		cmd := exec.Command("sh", "-c", h.command)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Env = append(os.Environ(),
			"XENV_KEY="+name,
			"XENV_VALUE="+vars[name],
		)

		if err := cmd.Run(); err != nil {
			// Report the failing key, never its value.
			return fmt.Errorf("hook command failed for key %s: %w", name, err)
		}
	}
	return nil
}
