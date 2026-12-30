package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/christopher-caldwell/op-handoff/internal/guide"
)

func runGuide(e *Env, in *invocation) error {
	format := "markdown"
	if in.has("format") {
		format = in.flags["format"]
	}
	if format != "markdown" && format != "json" {
		return fail(ExitUsage, "--format must be markdown or json")
	}
	out, err := guide.Render(strings.Join(in.args, " "), format, e.Version)
	if err != nil {
		if format == "json" {
			if json.NewEncoder(e.Stderr).Encode(map[string]string{"error": err.Error()}) == nil {
				return &exitError{code: ExitUsage, err: err, reported: true}
			}
		}
		return fail(ExitUsage, "%v", err)
	}
	fmt.Fprint(e.Stdout, out)
	return nil
}
