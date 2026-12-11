package cli

import (
	"fmt"
	"net/url"
)

type logEvent struct {
	TS  string `json:"ts"`
	Msg string `json:"msg"`
}

// cmdLogs implementa `prompt2site logs <sitio>`.
func (c *ctx) cmdLogs(args []string) int {
	fs := c.newFlagSet("logs")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "prompt2site logs: se espera un sitio")
	}
	client, err := c.ensureDaemon()
	if err != nil {
		return c.fail("daemon_error", "prompt2site logs: %v", err)
	}
	var out struct {
		Events []logEvent `json:"events"`
	}
	path := "/logs?name=" + url.QueryEscape(fs.Arg(0))
	if _, err := client.do("GET", path, nil, &out); err != nil {
		return c.fail("daemon_error", "prompt2site logs: %v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{
			"events": out.Events,
		})
		return ExitOK
	}
	for _, ev := range out.Events {
		fmt.Fprintf(c.out, "%s %s\n", ev.TS, ev.Msg)
	}
	return ExitOK
}
