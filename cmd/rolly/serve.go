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

	"github.com/pacphi/rolly/internal/core"
	"github.com/pacphi/rolly/internal/datadir"
	"github.com/pacphi/rolly/internal/demo"
	"github.com/pacphi/rolly/internal/intake"
	"github.com/pacphi/rolly/internal/mcp"
	"github.com/pacphi/rolly/internal/meta"
	"github.com/pacphi/rolly/internal/store"
	"github.com/pacphi/rolly/internal/web"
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
	words, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(words) > 0 {
		return usagef("serve takes no words after it, only --port <number>")
	}
	if *port < 0 || *port > 65535 {
		return usagef("--port must be a number from 1 to 65535 (or 0 to let the computer pick one)")
	}
	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()

	srv, err := web.New(web.Config{
		Core: o.core, DB: o.db, Now: a.now, Log: a.stderr, Version: version,
		Folders: intake.Folders{Photos: o.found.Photos(), Backups: o.found.Backups(), Imports: o.found.Imports()},
	})
	if err != nil {
		return err
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		return fmt.Errorf("rolly could not start on port %d (%w). Another program, or another rolly, may be using it. Try another: rolly serve --port %d", *port, err, *port+1)
	}
	actual := ln.Addr().(*net.TCPAddr).Port
	server := &http.Server{
		Handler:           srv.Handler(actual),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
	a.out("rolly is running, for this computer only. Your data folder: %s\n\nOpen this link in your browser:\n\n  %s\n\n"+
		"The link signs you in, so keep it to yourself. It stops working when rolly stops.\n\n"+
		"AI agents on this computer can connect at %s with a token. You make tokens in set-up (the lock), under Agents.\n\n"+
		"To stop rolly, press Ctrl+C in this window.\n",
		o.found.Dir, web.SignInURL(actual, srv.Code()), agentsURL(actual))

	failed := make(chan error, 1)
	go func() { failed <- server.Serve(ln) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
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
	if len(words) != 1 || a.dataDir != "" {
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
