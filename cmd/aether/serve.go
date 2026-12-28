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

	var provider ipc.SnapshotProvider
	if *herdrSocket != "" {
		adapter, err := live.NewAdapter(live.Config{Session: *session, AppID: *appID})
		must(err)
		reducer := queue.NewReducer(adapter)
		syncer := live.NewEventSync(reducer, adapter, func(ctx context.Context) (live.EventStream, error) {
			return live.DialHerdrEvents(ctx, *herdrSocket, 0)
		})
		provider = syncer.SnapshotFrame
		go func() {
			if err := syncer.RunOnce(ctx); err != nil && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "herdr event stream ended (queue marked stale): %v\n", err)
			}
		}()
	} else {
		adapter := queue.NewFakeAdapter("win-prior")
		reducer := queue.NewReducer(adapter)
		_ = reducer.ApplySnapshot(queue.Snapshot{
			Epoch: 1,
			Panes: []queue.HerdrPane{
				{
					Target: queue.TargetIdentity{
						MachineID: "node-fixture", ProjectID: "proj-forge", SessionID: "sess-forge",
						PaneID: "pane-1", ProcessGen: 1, EventRev: 1, AgentName: "claude", AppID: "aether-forge",
					},
					State:   queue.StateBlocked,
					Summary: "Fixture blocked item (read-only IPC)",
					Source:  "herdr.snapshot",
				},
			},
		})
		provider = func() ipc.QueueSnapshotFrame {
			return ipc.BuildQueueSnapshotFrame(reducer.Items(), reducer.Stats())
		}
	}

	srv, err := ipc.NewServer(ipc.ServerConfig{
		SocketPath: *socketPath,
		Provider:   provider,
	})
	must(err)

	fmt.Fprintf(os.Stderr, "aether read-only IPC listening on %s (protocol=%s)\n", srv.SocketPath(), ipc.ProtocolVersion)
	must(srv.Serve(ctx))
}
