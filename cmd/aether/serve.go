package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/blightedodyssey/Eggentic/internal/ipc"
	"github.com/blightedodyssey/Eggentic/internal/live"
	"github.com/blightedodyssey/Eggentic/internal/queue"
)

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	socketPath := fs.String("socket", "", "Unix socket path (default $XDG_RUNTIME_DIR/aether/aether.sock)")
	herdrSocket := fs.String("herdr-socket", "", "optional live Herdr Unix socket path for events.subscribe")
	session := fs.String("session", "", "optional Herdr session name for live mode")
	appID := fs.String("app-id", "", "deterministic compositor --app-id for live mode")
	_ = fs.Parse(args)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	provider, err := snapshotProvider(ctx, *herdrSocket, live.Config{Session: *session, AppID: *appID})
	must(err)

	srv, err := ipc.NewServer(ipc.ServerConfig{
		SocketPath: *socketPath,
		Provider:   provider,
	})
	must(err)

	fmt.Fprintf(os.Stderr, "aether read-only IPC listening on %s (protocol=%s)\n", srv.SocketPath(), ipc.ProtocolVersion)
	must(srv.Serve(ctx))
}

// snapshotProvider returns what the service offers. While no agent source is
// connected that is an empty list, never made-up entries.
func snapshotProvider(ctx context.Context, herdrSocket string, cfg live.Config) (ipc.SnapshotProvider, error) {
	if herdrSocket == "" {
		return func() ipc.QueueSnapshotFrame {
			return ipc.BuildQueueSnapshotFrame(nil, queue.Stats{})
		}, nil
	}
	adapter, err := live.NewAdapter(cfg)
	if err != nil {
		return nil, err
	}
	syncer := live.NewEventSync(queue.NewReducer(adapter), adapter, func(ctx context.Context) (live.EventStream, error) {
		return live.DialHerdrEvents(ctx, herdrSocket, 0)
	})
	go func() {
		if err := syncer.RunOnce(ctx); err != nil && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "herdr event stream ended (queue marked stale): %v\n", err)
		}
	}()
	return syncer.SnapshotFrame, nil
}
