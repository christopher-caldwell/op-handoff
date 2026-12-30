package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"op-local/internal/guide"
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
			_ = json.NewEncoder(e.Stderr).Encode(map[string]string{"error": err.Error()})
		}
		return fail(ExitUsage, "%v", err)
	}
	fmt.Fprint(e.Stdout, out)
	return nil
}
