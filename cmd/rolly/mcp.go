package main

import (
	"context"
	"fmt"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/mcp"
)

// tokenEnv is where `rolly mcp` finds its token. The MCP specification says a server started as a
// program should "retrieve credentials from the environment".
const tokenEnv = "ROLLY_TOKEN"

// cmdMCP is the door for agents that start rolly themselves: it speaks MCP on standard input and
// output until the agent closes the input.
//
// Standard output carries the protocol and nothing else, so everything meant for a person goes to
// standard error. The token is checked before the first request, so a wrong one is reported where
// the agent's own log will show it, and again on every request, so a revoked one stops working at
// once.
func cmdMCP(ctx context.Context, a *app, args []string) error {
	if err := a.noWords("mcp", args); err != nil {
		return err
	}
	secret := a.env.Getenv(tokenEnv)
	if secret == "" {
		return fmt.Errorf("rolly mcp needs a token, in the setting %s. Make one in rolly's set-up screens (the sprocket, then Agents), "+
			"and put it in the agent's own settings where it lists what to start. README.md shows how for each agent", tokenEnv)
	}
	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()
	who := func(ctx context.Context) (core.Actor, error) { return o.core.TokenActor(ctx, secret) }
	actor, err := who(ctx)
	if err != nil {
		return fmt.Errorf("the token in %s does not work: it is not one of this rolodex's tokens, or it was revoked. "+
			"Make a new one in rolly's set-up screens (the sprocket, then Agents). Your data folder: %s", tokenEnv, o.found.Dir)
	}
	may := "read and make changes"
	if actor.ReadOnly {
		may = "read only"
	}
	fmt.Fprintf(a.stderr, "rolly mcp: ready for the token %q (%s). Data folder: %s\n", actor.Name, may, o.found.Dir)
	return mcp.New(o.core, version, a.stderr).Serve(ctx, stdin, a.stdout, who)
}
