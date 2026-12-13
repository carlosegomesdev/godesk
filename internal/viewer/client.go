package viewer

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"godesk/internal/crypto"
	"godesk/internal/fs"
	"godesk/internal/protocol"
	"godesk/internal/rendezvous"
	"godesk/internal/transport"
)

// CodecCapabilities describes which hardware/software video codecs the viewer UI can decode.
type CodecCapabilities struct {
	VP8  bool `json:"vp8"`
	VP9  bool `json:"vp9"`
	H264 bool `json:"h264"`
	AV1  bool `json:"av1"`
}

// ConnectOptions configures a Viewer connection (either Direct IP or Rendezvous Peer ID).
type ConnectOptions struct {
	Target           string // IP[:port] for direct, or 9-digit Peer ID for rendezvous
	Password         string
	RendezvousServer string // if non-empty and UseRendezvous is true, dials via signaling/relay server
	RelayServer      string
	ServerPublicKey  string
	LicenceKey       string
	// Token: ficha de sessao do Amet (12/12/2026); vai no pedido ao servidor de sinalizacao.
	Token           string
	UseRendezvous   bool
	ForceRelay      bool
	MyID            string
	MyName          string
	SupportedCodecs *CodecCapabilities
}

// Callbacks receives asynchronous events from the remote host.
type Callbacks struct {
	OnVideoFrame   func(codec string, data []byte, key bool, display int32)
	OnChat         func(text string)
	OnClipboard    func(text string)
	OnFileResponse func(resp *protocol.FileResponse)
	OnDelay        func(rttMs int64)
	OnClose        func(reason string)
}

// Client manages an active remote desktop viewer session.
type Client struct {
	conn     *transport.FramedConn
	peerInfo *protocol.PeerInfo
	cb       Callbacks
	nextJob  atomic.Int32

	closeOnce sync.Once
	done      chan struct{}
}

// Connect establishes a GoDesk session and authenticates with the remote host.
func Connect(ctx context.Context, opts ConnectOptions, cb Callbacks) (*Client, error) {
	var (
		fc         *transport.FramedConn
		peerPubKey ed25519.PublicKey
	)

	if opts.UseRendezvous {
		res, err := rendezvous.DialPeerViaRendezvous(ctx, rendezvous.Config{
			RendezvousServer: opts.RendezvousServer,
			RelayServer:      opts.RelayServer,
			ServerPublicKey:  opts.ServerPublicKey,
			LicenceKey:       opts.LicenceKey,
			Token:            opts.Token,
		}, opts.Target, opts.ForceRelay)
		if err != nil {
			return nil, err
		}
		fc = res.Conn
		peerPubKey = res.PeerPubKey
	} else {
		addr := rendezvous.EnsurePort(opts.Target, rendezvous.PortDirect)
		d := net.Dialer{Timeout: rendezvous.ConnectTimeout}
		raw, err := d.DialContext(ctx, "tcp", addr)
		if err != nil {
			return nil, fmt.Errorf("viewer: dial %s: %w", addr, err)
		}
		fc = transport.NewFramedConn(raw)
	}

	cleanup := true
	defer func() {
		if cleanup {
			_ = fc.Close()
		}
	}()

	_ = fc.SetReadDeadline(time.Now().Add(15 * time.Second))

	// Read first message: either SignedId (secure channel) or Hash (unencrypted direct channel).
	firstMsg, err := fc.RecvMessage()
	if err != nil {
		return nil, fmt.Errorf("viewer: read initial message: %w", err)
	}

	var hashMsg *protocol.Hash
	if firstMsg.SignedId != nil {
		if err := performClientKeyExchange(fc, firstMsg.SignedId.ID, peerPubKey); err != nil {
			return nil, fmt.Errorf("viewer: key exchange: %w", err)
		}
		nextMsg, err := fc.RecvMessage()
		if err != nil {
			return nil, fmt.Errorf("viewer: read Hash after key exchange: %w", err)
		}
		if nextMsg.Hash == nil {
			return nil, errors.New("viewer: expected Hash message after key exchange")
		}
		hashMsg = nextMsg.Hash
	} else if firstMsg.Hash != nil {
		hashMsg = firstMsg.Hash
	} else {
		return nil, errors.New("viewer: unexpected initial message from host")
	}

	myName := opts.MyName
	if myName == "" {
		myName, _ = os.Hostname()
		if myName == "" {
			myName = "GoDesk-Viewer"
		}
	}
	myID := opts.MyID
	if myID == "" {
		myID = "godesk-web"
	}

	myPlatform := "Linux"
	switch runtime.GOOS {
	case "windows":
		myPlatform = "Windows"
	case "darwin":
		myPlatform = "Mac OS"
	}

	decoding := &protocol.SupportedDecoding{
		AbilityVP8:  1,
		AbilityVP9:  1,
		AbilityH264: 1,
		AbilityAV1:  1,
		Prefer:      4, // Prefer VP8 for universal zero-config WebCodecs compatibility
	}
	if opts.SupportedCodecs != nil {
		sc := opts.SupportedCodecs
		b2i := func(v bool) int32 {
			if v {
				return 1
			}
			return 0
		}
		decoding = &protocol.SupportedDecoding{
			AbilityVP8:  b2i(sc.VP8),
			AbilityVP9:  b2i(sc.VP9),
			AbilityH264: b2i(sc.H264),
			AbilityAV1:  b2i(sc.AV1),
			Prefer:      4, // VP8 first (universal CPU software fallback)
		}
		if !sc.VP8 && sc.VP9 {
			decoding.Prefer = 2
		} else if !sc.VP8 && !sc.VP9 && sc.H264 {
			decoding.Prefer = 3
		}
	}

	pwHash := crypto.HashPassword(opts.Password, hashMsg.Salt, hashMsg.Challenge)
	err = fc.SendMessage(&protocol.Message{
		LoginRequest: &protocol.LoginRequest{
			Username: opts.Target,
			Password: pwHash,
			MyID:     myID,
			MyName:   myName,
			Option: &protocol.OptionMessage{
				ImageQuality:      3, // Balanced
				SupportedDecoding: decoding,
			},
			Version:    rendezvous.Version,
			MyPlatform: myPlatform,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("viewer: send LoginRequest: %w", err)
	}

	// Wait for LoginResponse (skipping any PermissionInfo Misc packets sent right after Hash).
	var peerInfo *protocol.PeerInfo
	for i := 0; i < 16; i++ {
		resp, err := fc.RecvMessage()
		if err != nil {
			return nil, fmt.Errorf("viewer: recv LoginResponse: %w", err)
		}
		if resp.LoginResponse != nil {
			if resp.LoginResponse.Error != "" {
				return nil, fmt.Errorf("viewer: login rejected: %s", resp.LoginResponse.Error)
			}
			peerInfo = resp.LoginResponse.PeerInfo
			break
		}
	}
	if peerInfo == nil {
		return nil, errors.New("viewer: did not receive PeerInfo in LoginResponse")
	}

	fc.SetMaxPacketLen(transport.DefaultMaxPacketSize)
	_ = fc.SetReadDeadline(time.Time{})

	cleanup = false
	c := &Client{
		conn:     fc,
		peerInfo: peerInfo,
		cb:       cb,
		done:     make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

func performClientKeyExchange(fc *transport.FramedConn, signedID []byte, peerPub ed25519.PublicKey) error {
	var (
		idpk *protocol.IdPk
		err  error
	)
	if len(peerPub) == ed25519.PublicKeySize {
		idpk, err = crypto.VerifyIdPk(signedID, peerPub)
	} else {
		idpk, err = crypto.ParseUnsignedIdPk(signedID)
	}
	if err != nil {
		return err
	}

	var theirPub [crypto.KeySize]byte
	copy(theirPub[:], idpk.PK)

	ourPub, sealed, symKey, err := crypto.CreateSymmetricKeyMsg(theirPub)
	if err != nil {
		return err
	}

	picked := crypto.KxVersion0
	if err := fc.SendMessage(&protocol.Message{
		PublicKey: &protocol.PublicKey{
			AsymmetricValue: ourPub,
			SymmetricValue:  sealed,
			KxVersion:       picked,
		},
	}); err != nil {
		return err
	}

	cipher := crypto.NewStreamCipher(symKey, true, &crypto.KxTranscript{
		InitiatorPK: ourPub,
		ResponderPK: theirPub[:],
		Advertised:  idpk.KxVersion,
		Picked:      picked,
	})
	fc.SetCipher(cipher)
	return nil
}

func (c *Client) PeerInfo() *protocol.PeerInfo {
	return c.peerInfo
}

func (c *Client) IsEncrypted() bool {
	return c.conn.IsEncrypted()
}

func (c *Client) Close() error {
	var err error
	c.closeOnce.Do(func() {
		close(c.done)
		err = c.conn.Close()
	})
	return err
}

func (c *Client) readLoop() {
	reason := "disconnected"
	defer func() {
		_ = c.Close()
		if c.cb.OnClose != nil {
			c.cb.OnClose(reason)
		}
	}()

	for {
		msg, err := c.conn.RecvMessage()
		if err != nil {
			reason = err.Error()
			return
		}
		switch {
		case msg.VideoFrame != nil:
			c.handleVideoFrame(msg.VideoFrame)

		case msg.TestDelay != nil:
			if !msg.TestDelay.FromClient {
				_ = c.conn.SendMessage(&protocol.Message{TestDelay: msg.TestDelay})
			} else if c.cb.OnDelay != nil {
				rtt := time.Now().UnixMilli() - msg.TestDelay.Time
				if rtt >= 0 {
					c.cb.OnDelay(rtt)
				}
			}

		case msg.Misc != nil:
			if msg.Misc.ChatMessage != nil && c.cb.OnChat != nil {
				c.cb.OnChat(msg.Misc.ChatMessage.Text)
			}
			if msg.Misc.CloseReason != "" {
				reason = msg.Misc.CloseReason
				return
			}

		case msg.Clipboard != nil:
			if msg.Clipboard.Format == protocol.ClipboardFormatText && c.cb.OnClipboard != nil {
				c.cb.OnClipboard(string(msg.Clipboard.Content))
			}

		case msg.FileResponse != nil:
			if c.cb.OnFileResponse != nil {
				c.cb.OnFileResponse(msg.FileResponse)
			}
		}
	}
}

func (c *Client) handleVideoFrame(vf *protocol.VideoFrame) {
	if c.cb.OnVideoFrame == nil {
		return
	}
	emit := func(codec string, frames *protocol.EncodedVideoFrames) {
		if frames == nil {
			return
		}
		for _, f := range frames.Frames {
			if f != nil && len(f.Data) > 0 {
				c.cb.OnVideoFrame(codec, f.Data, f.Key, vf.Display)
			}
		}
	}
	switch {
	case vf.JPEGs != nil:
		emit("jpeg", vf.JPEGs)
	case vf.H264s != nil:
		emit("h264", vf.H264s)
	case vf.VP8s != nil:
		emit("vp8", vf.VP8s)
	case vf.VP9s != nil:
		emit("vp9", vf.VP9s)
	case vf.H265s != nil:
		emit("h265", vf.H265s)
	case vf.AV1s != nil:
		emit("av1", vf.AV1s)
	}
}

func (c *Client) SendMouse(ev *protocol.MouseEvent) error {
	return c.conn.SendMessage(&protocol.Message{MouseEvent: ev})
}

func (c *Client) SendKey(ev *protocol.KeyEvent) error {
	return c.conn.SendMessage(&protocol.Message{KeyEvent: ev})
}

func (c *Client) SendChat(text string) error {
	return c.conn.SendMessage(&protocol.Message{
		Misc: &protocol.Misc{ChatMessage: &protocol.ChatMessage{Text: text}},
	})
}

func (c *Client) SendClipboard(text string) error {
	return c.conn.SendMessage(&protocol.Message{
		Clipboard: &protocol.Clipboard{
			Format:  protocol.ClipboardFormatText,
			Content: []byte(text),
		},
	})
}

func (c *Client) SendOption(imageQuality, customQuality, customFPS int32) error {
	return c.conn.SendMessage(&protocol.Message{
		Misc: &protocol.Misc{
			Option: &protocol.OptionMessage{
				ImageQuality:       imageQuality,
				CustomImageQuality: customQuality,
				CustomFPS:          customFPS,
			},
		},
	})
}

func (c *Client) SwitchDisplay(idx int32) error {
	return c.conn.SendMessage(&protocol.Message{
		Misc: &protocol.Misc{SwitchDisplay: &protocol.SwitchDisplay{Display: idx}},
	})
}

func (c *Client) RequestRefresh() error {
	return c.conn.SendMessage(&protocol.Message{
		Misc: &protocol.Misc{RefreshVideo: true},
	})
}

func (c *Client) SendPing() error {
	return c.conn.SendMessage(&protocol.Message{
		TestDelay: &protocol.TestDelay{Time: time.Now().UnixMilli(), FromClient: true},
	})
}

func (c *Client) ReadDir(path string, includeHidden bool) error {
	return c.conn.SendMessage(&protocol.Message{
		FileAction: &protocol.FileAction{
			ReadDir: &protocol.ReadDir{Path: path, IncludeHidden: includeHidden},
		},
	})
}

func (c *Client) DownloadFile(remotePath string) (int32, error) {
	id := c.nextJob.Add(1)
	err := c.conn.SendMessage(&protocol.Message{
		FileAction: &protocol.FileAction{
			Send: &protocol.FileTransferSendRequest{
				ID:      id,
				Path:    remotePath,
				FileNum: 0,
			},
		},
	})
	return id, err
}

func (c *Client) UploadFile(remoteDir, fileName string, data []byte) (int32, error) {
	id := c.nextJob.Add(1)
	err := c.conn.SendMessage(&protocol.Message{
		FileAction: &protocol.FileAction{
			Receive: &protocol.FileTransferReceiveRequest{
				ID:   id,
				Path: remoteDir,
				Files: []*protocol.FileEntry{{
					EntryType: protocol.FileTypeFile,
					Name:      fileName,
					Size:      uint64(len(data)),
				}},
				TotalSize: uint64(len(data)),
			},
		},
	})
	if err != nil {
		return id, err
	}

	var blkID uint32
	for off := 0; off < len(data); off += fs.ChunkSize {
		end := off + fs.ChunkSize
		if end > len(data) {
			end = len(data)
		}
		if err := c.conn.SendMessage(&protocol.Message{
			FileResponse: &protocol.FileResponse{
				Block: &protocol.FileTransferBlock{
					ID:      id,
					FileNum: 0,
					Data:    data[off:end],
					BlkID:   blkID,
				},
			},
		}); err != nil {
			return id, err
		}
		blkID++
	}
	err = c.conn.SendMessage(&protocol.Message{
		FileResponse: &protocol.FileResponse{
			Done: &protocol.FileTransferDone{ID: id, FileNum: 0},
		},
	})
	return id, err
}

func (c *Client) CreateDir(remotePath string) error {
	id := c.nextJob.Add(1)
	return c.conn.SendMessage(&protocol.Message{
		FileAction: &protocol.FileAction{
			Create: &protocol.FileDirCreate{ID: id, Path: remotePath},
		},
	})
}

func (c *Client) RemoveFile(remotePath string) error {
	id := c.nextJob.Add(1)
	return c.conn.SendMessage(&protocol.Message{
		FileAction: &protocol.FileAction{
			RemoveFile: &protocol.FileRemoveFile{ID: id, Path: remotePath},
		},
	})
}

func (c *Client) RemoveDir(remotePath string, recursive bool) error {
	id := c.nextJob.Add(1)
	return c.conn.SendMessage(&protocol.Message{
		FileAction: &protocol.FileAction{
			RemoveDir: &protocol.FileRemoveDir{ID: id, Path: remotePath, Recursive: recursive},
		},
	})
}

func (c *Client) Rename(remotePath, newName string) error {
	id := c.nextJob.Add(1)
	return c.conn.SendMessage(&protocol.Message{
		FileAction: &protocol.FileAction{
			Rename: &protocol.FileRename{ID: id, Path: remotePath, NewName: newName},
		},
	})
}
