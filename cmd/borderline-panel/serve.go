package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/arrange"
	"github.com/blightedodyssey/Eggentic/internal/ipc"
	"github.com/blightedodyssey/Eggentic/internal/live"
	"github.com/blightedodyssey/Eggentic/internal/queue"
	"github.com/blightedodyssey/Eggentic/internal/sources"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

// arrangeEnd is how long the end of the service waits for a change that is
// still being made.
const arrangeEnd = 10 * time.Second

func runServe(args []string) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	must(serve(ctx, args))
}

// serve answers until ctx ends.
func serve(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	socketPath := fs.String("socket", "", "Unix socket path (default $XDG_RUNTIME_DIR/borderline/borderline.sock)")
	sourcesDir := fs.String("sources", "", "folder where agent apps put their read-only sockets; it is made private to you (default: sources, beside the socket)")
	herdrSocket := fs.String("herdr-socket", "", "optional live Herdr Unix socket path for events.subscribe; the bar then gets changes only when its panel opens")
	session := fs.String("session", "", "optional Herdr session name for live mode")
	appID := fs.String("app-id", "", "deterministic compositor --app-id for live mode")
	_ = fs.Parse(args)

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	if *socketPath == "" {
		path, err := ipc.DefaultSocketPath()
		if err != nil {
			return err
		}
		*socketPath = path
	}
	if *sourcesDir == "" {
		*sourcesDir = filepath.Join(filepath.Dir(*socketPath), "sources")
	}
	provider, changed, err := agentSource(ctx, *sourcesDir, *herdrSocket, live.Config{Session: *session, AppID: *appID})
	if err != nil {
		return err
	}

	srv, err := ipc.NewServer(ipc.ServerConfig{
		SocketPath: *socketPath,
		Provider:   provider,
		Changed:    changed,
	})
	if err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "borderline-panel: read-only IPC listening on %s (protocol=%s)\n", srv.SocketPath(), ipc.ProtocolVersion)
	arranged := make(chan struct{})
	go func() {
		defer close(arranged)
		// The agents on the bar don't depend on this, so they stay.
		if err := serveArrange(ctx, arrange.SocketPath(*socketPath)); err != nil {
			fmt.Fprintf(os.Stderr, "borderline-panel: arranging windows is off: %v\n", err)
		}
	}()
	err = srv.Serve(ctx)
	stop()
	select {
	case <-arranged:
	case <-time.After(arrangeEnd):
		fmt.Fprintln(os.Stderr, "borderline-panel: arranging windows did not end in time")
	}
	return err
}

// serveArrange lets the panel move, pin and restore windows, over a socket of
// its own beside the read-only one.
func serveArrange(ctx context.Context, socketPath string) error {
	undoPath, err := workspace.DefaultUndoPath()
	if err != nil {
		return err
	}
	layouts, err := arrange.DefaultLayoutsDir()
	if err != nil {
		return err
	}
	hypr := &arrange.Hyprland{}
	return arrange.NewService(arrange.Config{
		Session:   workspace.NewLiveDesk(hypr, workspace.DefaultOmarchyState()),
		Layouts:   arrange.Layouts{Dir: layouts},
		UndoPath:  undoPath,
		Changed:   hypr.Changed,
		SessionID: hypr.Signature,
		Log: func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, format+"\n", args...)
		},
	}).Serve(ctx, socketPath)
}

// agentSource returns what the service offers: the agents of every app that has
// a socket in sourcesDir, or those of Herdr when its socket is given. While
// there are none that is an empty list, never made-up entries.
func agentSource(ctx context.Context, sourcesDir, herdrSocket string, cfg live.Config) (ipc.SnapshotProvider, ipc.ChangeNotifier, error) {
	if herdrSocket == "" {
		set, err := sources.Follow(ctx, sourcesDir, func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, format+"\n", args...)
		})
		if err != nil {
			return nil, nil, err
		}
		return set.Snapshot, set.Changed, nil
	}
	adapter, err := live.NewAdapter(cfg)
	if err != nil {
		return nil, nil, err
	}
	syncer := live.NewEventSync(queue.NewReducer(adapter), adapter, func(ctx context.Context) (live.EventStream, error) {
		return live.DialHerdrEvents(ctx, herdrSocket, 0)
	})
	go func() {
		if err := syncer.RunOnce(ctx); err != nil && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "herdr event stream ended (queue marked stale): %v\n", err)
		}
	}()
	return syncer.SnapshotFrame, nil, nil
}
