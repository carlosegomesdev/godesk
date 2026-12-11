package host

import (
	"context"
	"net"
	"testing"
	"time"

	"godesk/internal/protocol"
	"godesk/internal/viewer"
)

func TestHostViewerEndToEnd(t *testing.T) {
	for _, secure := range []bool{true, false} {
		name := "plaintext"
		if secure {
			name = "nacl-encrypted"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			chatReceived := make(chan string, 1)
			srv, err := NewServer(Config{
				ID:           "999111222",
				Password:     "test-secret-123",
				SecureDirect: secure,
				FPS:          5,
				OnChat: func(peerName, text string) {
					chatReceived <- text
				},
			})
			if err != nil {
				t.Fatalf("NewServer: %v", err)
			}

			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatalf("listen: %v", err)
			}
			go func() {
				_ = srv.ServeListener(ctx, ln)
			}()

			// 1. Wrong password must be rejected.
			if _, err := viewer.Connect(ctx, viewer.ConnectOptions{
				Target:   ln.Addr().String(),
				Password: "wrong-password",
			}, viewer.Callbacks{}); err == nil {
				t.Fatal("expected wrong password to be rejected")
			}

			// 2. Correct password authenticates and receives PeerInfo + Dir + Chat.
			dirCh := make(chan *protocol.FileDirectory, 1)
			cli, err := viewer.Connect(ctx, viewer.ConnectOptions{
				Target:   ln.Addr().String(),
				Password: "test-secret-123",
				MyName:   "TestViewer",
			}, viewer.Callbacks{
				OnFileResponse: func(resp *protocol.FileResponse) {
					if resp.Dir != nil {
						dirCh <- resp.Dir
					}
				},
			})
			if err != nil {
				t.Fatalf("viewer.Connect failed: %v", err)
			}
			defer cli.Close()

			if cli.IsEncrypted() != secure {
				t.Fatalf("encrypted=%v, want %v", cli.IsEncrypted(), secure)
			}
			if cli.PeerInfo() == nil || len(cli.PeerInfo().Displays) == 0 {
				t.Fatalf("expected valid PeerInfo with displays, got %+v", cli.PeerInfo())
			}

			if err := cli.SendChat("Oi Host!"); err != nil {
				t.Fatalf("SendChat: %v", err)
			}
			select {
			case txt := <-chatReceived:
				if txt != "Oi Host!" {
					t.Fatalf("chat text=%q, want 'Oi Host!'", txt)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("timeout waiting for chat message on host")
			}

			if err := cli.ReadDir(".", false); err != nil {
				t.Fatalf("ReadDir: %v", err)
			}
			select {
			case dir := <-dirCh:
				if dir.Path == "" {
					t.Fatal("expected non-empty directory path")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("timeout waiting for directory listing")
			}
		})
	}
}

func TestFixedAndTemporaryPasswords(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv, err := NewServer(Config{
		ID:            "111222333",
		Password:      "temp-1234",
		FixedPassword: "fixed-9999",
		PasswordMode:  PasswordModeBoth,
		SecureDirect:  true,
		FPS:           5,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.ServeListener(ctx, ln) }()

	// Both temporary and fixed passwords work in "both" mode.
	for _, pw := range []string{"temp-1234", "fixed-9999"} {
		c, err := viewer.Connect(ctx, viewer.ConnectOptions{Target: ln.Addr().String(), Password: pw}, viewer.Callbacks{})
		if err != nil {
			t.Fatalf("expected password %q to succeed in both mode: %v", pw, err)
		}
		_ = c.Close()
	}

	// Switch to permanent-only mode with a new fixed password.
	newFixed := "MinhaFixa2026!"
	if _, err := srv.UpdatePasswordSettings(&newFixed, PasswordModePermanent, false); err != nil {
		t.Fatalf("UpdatePasswordSettings: %v", err)
	}

	// Temporary password must now fail.
	if _, err := viewer.Connect(ctx, viewer.ConnectOptions{Target: ln.Addr().String(), Password: "temp-1234"}, viewer.Callbacks{}); err == nil {
		t.Fatal("expected temporary password to be rejected in permanent-only mode")
	}

	// New fixed password must succeed.
	c, err := viewer.Connect(ctx, viewer.ConnectOptions{Target: ln.Addr().String(), Password: newFixed}, viewer.Callbacks{})
	if err != nil {
		t.Fatalf("expected new fixed password to succeed: %v", err)
	}
	_ = c.Close()
}
