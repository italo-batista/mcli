package cli

import (
	"bufio"
	"fmt"
	"strings"

	"github.com/italo-batista/mcli/internal/core"
)

// confirm asks a yes/no question. Without a terminal and without --yes it refuses with
// a usage error so scripts never block on a prompt.
func (a *App) confirm(question string, yes bool) error {
	if yes {
		return nil
	}
	if a.IsTTY == nil || !a.IsTTY() {
		return core.NewUserError(core.ExitCodeUsage, "confirmation required", "no terminal to ask", "re-run with --yes", nil)
	}
	_, _ = fmt.Fprintf(a.Out, "%s [y/N]: ", question)
	ans, _ := bufio.NewReader(a.In).ReadString('\n')
	if a := strings.ToLower(strings.TrimSpace(ans)); a != "y" && a != "yes" {
		return core.NewUserError(core.ExitCodeGeneric, "cancelled", "", "nothing was changed", nil)
	}
	return nil
}
