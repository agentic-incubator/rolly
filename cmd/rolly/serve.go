package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/datadir"
	"github.com/agentic-incubator/rolly/internal/demo"
	"github.com/agentic-incubator/rolly/internal/hunter"
	"github.com/agentic-incubator/rolly/internal/intake"
	"github.com/agentic-incubator/rolly/internal/mcp"
	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/remote"
	"github.com/agentic-incubator/rolly/internal/store"
	"github.com/agentic-incubator/rolly/internal/web"
)

// defaultPort is where `rolly serve` listens unless told otherwise.
const defaultPort = 7655

// cmdServe runs the rolodex in a browser, for this computer only.
//
// The address is always 127.0.0.1, written out in full: the name "localhost" can be pointed
// somewhere else, and an empty host would listen to the whole network.
func cmdServe(ctx context.Context, a *app, args []string) error {
	fs := a.flags("serve")
	port := fs.Int("port", defaultPort, "")
	remotePort := fs.Int("remote-port", -1, "")
	words, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(words) > 0 {
		return usagef("serve takes no words after it, only --port <number> and --remote-port <number>")
	}
	if *port < 0 || *port > 65535 {
		return usagef("--port must be a number from 1 to 65535 (or 0 to let the computer pick one)")
	}
	if *remotePort < -1 || *remotePort > 65535 {
		return usagef("--remote-port must be a number from 1 to 65535 (or 0 to let the computer pick one)")
	}
	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()

	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		return fmt.Errorf("rolly could not start on port %d (%w). Another program, or another rolly, may be using it. Try another: rolly serve --port %d", *port, err, *port+1)
	}
	defer func() { _ = ln.Close() }()
	actual := ln.Addr().(*net.TCPAddr).Port

	// The remote door (ADR-007) has a port of its own, on this computer only like the first. It is
	// opened only if the owner switched the door on in set-up. rolly never makes the port public:
	// that takes a tunnel the owner runs.
	door := remote.New(o.core, mcp.New(o.core, version, a.stderr), a.now, a.stderr)
	// A connection approved just before rolly was last stopped may never have been collected.
	door.Tidy(ctx)
	state, err := o.core.Remote(ctx)
	if err != nil {
		return err
	}
	var remoteLn net.Listener
	remoteLocal := ""
	if state.Open() {
		want := *remotePort
		if want < 0 {
			want = 0
			if actual < 65535 {
				want = actual + 1
			}
		}
		remoteLn, err = (&net.ListenConfig{}).Listen(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(want)))
		if err != nil {
			return fmt.Errorf("the remote door is switched on, but rolly could not open its port %d (%w). Try another: rolly serve --remote-port %d", want, err, want+1)
		}
		defer func() { _ = remoteLn.Close() }()
		remoteLocal = "http://" + remoteLn.Addr().String()
	}

	srv, err := web.New(web.Config{
		Core: o.core, DB: o.db, Now: a.now, Log: a.stderr, Version: version,
		AgentCommand: "rolly mcp" + a.where(o.found),
		Folders:      intake.Folders{Photos: o.found.Photos(), Backups: o.found.Backups(), Imports: o.found.Imports()},
		Remote:       door, RemoteLocal: remoteLocal,
		HunterKeys: hunter.Keys{Dir: o.found.Dir, Env: a.env.Getenv(hunter.KeyVariable)},
	})
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           srv.Handler(actual),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
	a.out("rolly is running, for this computer only. Your data folder: %s\n\nOpen this link in your browser:\n\n  %s\n\n"+
		"The link signs you in, so keep it to yourself. It stops working when rolly stops.\n\n"+
		"AI agents on this computer can connect at %s with a token. You make tokens in set-up (the sprocket), under Agents.\n\n"+
		"To stop rolly, press Ctrl+C in this window.\n",
		o.found.Dir, web.SignInURL(actual, srv.Code()), agentsURL(actual))

	failed := make(chan error, 2)
	go func() { failed <- server.Serve(ln) }()
	var remoteServer *http.Server
	if remoteLn != nil {
		// Strangers can reach this one through the tunnel, so it gives each request little time
		// and little room.
		remoteServer = &http.Server{
			Handler:           door.Handler(),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      60 * time.Second,
			IdleTimeout:       time.Minute,
			MaxHeaderBytes:    32 << 10,
		}
		go func() { failed <- remoteServer.Serve(remoteLn) }()
		a.out("\nThe remote door is switched ON. It is open on this computer at %s and answers for %s.\n"+
			"It reaches the internet only while a tunnel you run points at that address. Point a tunnel at nothing else.\n"+
			"To switch it off: set-up (the sprocket), under Agents.\n", remoteLocal, state.Address)
	} else if state.On {
		a.out("\nThe remote door is switched on but has no public address, so it is closed.\n")
	}
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if remoteServer != nil {
		if err := remoteServer.Shutdown(stop); err != nil {
			_ = remoteServer.Close()
		}
	}
	if err := server.Shutdown(stop); err != nil {
		_ = server.Close()
	}
	a.out("\nrolly has stopped.\n")
	return nil
}

// agentsURL is where agents connect to a rolly that is serving on port.
func agentsURL(port int) string {
	return "http://127.0.0.1:" + strconv.Itoa(port) + mcp.Path
}

// cmdDemo makes a rolodex of made-up people in a new folder, for trying rolly out. It never touches
// the settings file, so it cannot come between the owner and their own data.
func cmdDemo(ctx context.Context, a *app, args []string) error {
	words, err := parse(a.flags("demo"), args)
	if err != nil {
		return err
	}
	if len(words) != 1 || a.dataDir != "" || a.collection != "" {
		return usagef("demo takes one thing: the new folder to make, for example: rolly demo ./rolly-demo")
	}
	dir := a.env.Abs(words[0])
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("%s is already there. Name a folder that does not exist yet, so nothing of yours is touched", dir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	found, err := datadir.MakeLayout(dir)
	if err != nil {
		return fmt.Errorf("make the folder %s: %w", dir, err)
	}
	db, err := store.Create(ctx, found.DB())
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := db.Write(ctx, func(tx *sql.Tx) error { return meta.Seed(ctx, tx) }); err != nil {
		return err
	}
	svc := core.New(db, found.Photos())
	svc.Now = a.now
	scratch, err := os.MkdirTemp("", "rolly-demo-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	if err := demo.Fill(ctx, svc, scratch); err != nil {
		return err
	}
	a.out("Made a practice rolodex of made-up people in %s.\nNobody in it is real. To look at it:\n\n  rolly serve --data-dir %s\n\n"+
		"Your own rolodex and your settings file were not touched.\n", found.Dir, found.Dir)
	return nil
}
