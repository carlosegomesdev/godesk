package protocol

// Exact RustDesk constants from src/common.rs (`pub mod input`).
const (
	MouseTypeMove         int32 = 0
	MouseTypeDown         int32 = 1
	MouseTypeUp           int32 = 2
	MouseTypeWheel        int32 = 3
	MouseTypeTrackpad     int32 = 4
	MouseTypeMoveRelative int32 = 5
	MouseTypeMask         int32 = 0x7

	MouseButtonLeft    int32 = 0x01
	MouseButtonRight   int32 = 0x02
	MouseButtonWheel   int32 = 0x04
	MouseButtonBack    int32 = 0x08
	MouseButtonForward int32 = 0x10
)

// KeyboardMode matches hbb.KeyboardMode in message.proto.
type KeyboardMode int32

const (
	KeyboardModeLegacy    KeyboardMode = 0
	KeyboardModeMap       KeyboardMode = 1
	KeyboardModeTranslate KeyboardMode = 2
	KeyboardModeAuto      KeyboardMode = 3
)

// ControlKey matches hbb.ControlKey in message.proto.
type ControlKey int32

const (
	ControlKeyUnknown    ControlKey = 0
	ControlKeyAlt        ControlKey = 1
	ControlKeyBackspace  ControlKey = 2
	ControlKeyCapsLock   ControlKey = 3
	ControlKeyControl    ControlKey = 4
	ControlKeyDelete     ControlKey = 5
	ControlKeyDownArrow  ControlKey = 6
	ControlKeyEnd        ControlKey = 7
	ControlKeyEscape     ControlKey = 8
	ControlKeyF1         ControlKey = 9
	ControlKeyF10        ControlKey = 10
	ControlKeyF11        ControlKey = 11
	ControlKeyF12        ControlKey = 12
	ControlKeyF2         ControlKey = 13
	ControlKeyF3         ControlKey = 14
	ControlKeyF4         ControlKey = 15
	ControlKeyF5         ControlKey = 16
	ControlKeyF6         ControlKey = 17
	ControlKeyF7         ControlKey = 18
	ControlKeyF8         ControlKey = 19
	ControlKeyF9         ControlKey = 20
	ControlKeyHome       ControlKey = 21
	ControlKeyLeftArrow  ControlKey = 22
	ControlKeyMeta       ControlKey = 23
	ControlKeyOption     ControlKey = 24
	ControlKeyPageDown   ControlKey = 25
	ControlKeyPageUp     ControlKey = 26
	ControlKeyReturn     ControlKey = 27
	ControlKeyRightArrow ControlKey = 28
	ControlKeyShift      ControlKey = 29
	ControlKeySpace      ControlKey = 30
	ControlKeyTab        ControlKey = 31
	ControlKeyUpArrow    ControlKey = 32
	ControlKeyNumpad0    ControlKey = 33
	ControlKeyNumpad1    ControlKey = 34
	ControlKeyNumpad2    ControlKey = 35
	ControlKeyNumpad3    ControlKey = 36
	ControlKeyNumpad4    ControlKey = 37
	ControlKeyNumpad5    ControlKey = 38
	ControlKeyNumpad6    ControlKey = 39
	ControlKeyNumpad7    ControlKey = 40
	ControlKeyNumpad8    ControlKey = 41
	ControlKeyNumpad9    ControlKey = 42
	ControlKeyPause      ControlKey = 46
	ControlKeySnapshot   ControlKey = 57
	ControlKeyInsert     ControlKey = 58
	ControlKeyScroll     ControlKey = 62
	ControlKeyNumLock    ControlKey = 63
	ControlKeyRWin       ControlKey = 64
	ControlKeyApps       ControlKey = 65
	ControlKeyNumpadEnt  ControlKey = 72
	ControlKeyRShift     ControlKey = 73
	ControlKeyRControl   ControlKey = 74
	ControlKeyRAlt       ControlKey = 75
	ControlKeyCtrlAltDel ControlKey = 100
	ControlKeyLockScreen ControlKey = 101
)

// FileType matches hbb.FileType in message.proto.
type FileType int32

const (
	FileTypeDir      FileType = 0
	FileTypeDirLink  FileType = 2
	FileTypeDirDrive FileType = 3
	FileTypeFile     FileType = 4
	FileTypeFileLink FileType = 5
)

type ClipboardFormat int32

const (
	ClipboardFormatText ClipboardFormat = 0
	ClipboardFormatRtf  ClipboardFormat = 1
	ClipboardFormatHtml ClipboardFormat = 2
	ClipboardFormatPng  ClipboardFormat = 22
)

// Message is the top-level RustDesk session envelope (hbb.Message).
type Message struct {
	SignedId           *SignedId
	PublicKey          *PublicKey
	TestDelay          *TestDelay
	VideoFrame         *VideoFrame
	LoginRequest       *LoginRequest
	LoginResponse      *LoginResponse
	Hash               *Hash
	MouseEvent         *MouseEvent
	KeyEvent           *KeyEvent
	Clipboard          *Clipboard
	FileAction         *FileAction
	FileResponse       *FileResponse
	Misc               *Misc
	PeerInfo           *PeerInfo
	ScreenshotRequest  *ScreenshotRequest
	ScreenshotResponse *ScreenshotResponse
}

type SignedId struct {
	ID []byte // field 1
}

type PublicKey struct {
	AsymmetricValue []byte // field 1
	SymmetricValue  []byte // field 2
	KxVersion       uint32 // field 3
}

type TestDelay struct {
	Time          int64  // field 1
	FromClient    bool   // field 2
	LastDelay     uint32 // field 3
	TargetBitrate uint32 // field 4
}

type EncodedVideoFrame struct {
	Data []byte // field 1
	Key  bool   // field 2
	Pts  int64  // field 3
}

type EncodedVideoFrames struct {
	Frames []*EncodedVideoFrame // field 1
}

type RGB struct {
	Compress bool // field 1
}

// VideoFrame matches hbb.VideoFrame (field 6=vp9s, 7=rgb, 10=h264s, 11=h265s, 12=vp8s, 13=av1s, 14=display).
// Field 15 (JPEGs) is a backwards-compatible GoDesk extension for pure-Go low-latency JPEG streaming.
type VideoFrame struct {
	VP9s    *EncodedVideoFrames // field 6
	RGB     *RGB                // field 7
	H264s   *EncodedVideoFrames // field 10
	H265s   *EncodedVideoFrames // field 11
	VP8s    *EncodedVideoFrames // field 12
	AV1s    *EncodedVideoFrames // field 13
	Display int32               // field 14
	JPEGs   *EncodedVideoFrames // field 15 (GoDesk pure-Go extension)
}

type DisplayInfo struct {
	X              int32   // field 1 (sint32)
	Y              int32   // field 2 (sint32)
	Width          int32   // field 3
	Height         int32   // field 4
	Name           string  // field 5
	Online         bool    // field 6
	CursorEmbedded bool    // field 7
	Scale          float64 // field 9 (double)
}

type PeerInfo struct {
	Username       string         // field 1
	Hostname       string         // field 2
	Platform       string         // field 3
	Displays       []*DisplayInfo // field 4
	CurrentDisplay int32          // field 5
	SasEnabled     bool           // field 6
	Version        string         // field 7
}

type FileTransferMode struct {
	Dir        string // field 1
	ShowHidden bool   // field 2
}

type LoginRequest struct {
	Username         string            // field 1
	Password         []byte            // field 2
	MyID             string            // field 4
	MyName           string            // field 5
	Option           *OptionMessage    // field 6
	FileTransfer     *FileTransferMode // field 7
	VideoAckRequired bool              // field 9
	SessionID        uint64            // field 10
	Version          string            // field 11
	MyPlatform       string            // field 13
}

type LoginResponse struct {
	Error    string    // field 1
	PeerInfo *PeerInfo // field 2
}

type Hash struct {
	Salt      string // field 1
	Challenge string // field 2
}

type MouseEvent struct {
	Mask      int32        // field 1
	X         int32        // field 2 (sint32)
	Y         int32        // field 3 (sint32)
	Modifiers []ControlKey // field 4
}

type KeyEvent struct {
	Down       bool         // field 1
	Press      bool         // field 2
	ControlKey ControlKey   // field 3 (oneof)
	HasControl bool         // distinguishes explicit ControlKey
	Chr        uint32       // field 4 (oneof)
	HasChr     bool
	Unicode    uint32       // field 5 (oneof)
	HasUnicode bool
	Seq        string       // field 6 (oneof)
	Modifiers  []ControlKey // field 8
	Mode       KeyboardMode // field 9
}

type Clipboard struct {
	Compress bool            // field 1
	Content  []byte          // field 2
	Width    int32           // field 3
	Height   int32           // field 4
	Format   ClipboardFormat // field 5
}

type FileEntry struct {
	EntryType    FileType // field 1
	Name         string   // field 2
	IsHidden     bool     // field 3
	Size         uint64   // field 4
	ModifiedTime uint64   // field 5
}

type FileDirectory struct {
	ID      int32        // field 1
	Path    string       // field 2
	Entries []*FileEntry // field 3
}

type ReadDir struct {
	Path          string // field 1
	IncludeHidden bool   // field 2
}

type FileTransferSendRequest struct {
	ID            int32  // field 1
	Path          string // field 2
	IncludeHidden bool   // field 3
	FileNum       int32  // field 4
}

type FileTransferReceiveRequest struct {
	ID        int32        // field 1
	Path      string       // field 2
	Files     []*FileEntry // field 3
	FileNum   int32        // field 4
	TotalSize uint64       // field 5
}

type FileDirCreate struct {
	ID   int32  // field 1
	Path string // field 2
}

type FileRemoveDir struct {
	ID        int32  // field 1
	Path      string // field 2
	Recursive bool   // field 3
}

type FileRemoveFile struct {
	ID      int32  // field 1
	Path    string // field 2
	FileNum int32  // field 3 (sint32)
}

type FileTransferCancel struct {
	ID int32 // field 1
}

type FileRename struct {
	ID      int32  // field 1
	Path    string // field 2
	NewName string // field 3
}

type FileTransferSendConfirmRequest struct {
	ID        int32  // field 1
	FileNum   int32  // field 2 (sint32)
	Skip      bool   // field 3 (oneof)
	OffsetBlk uint32 // field 4 (oneof)
}

type FileAction struct {
	ReadDir     *ReadDir                        // field 1
	Send        *FileTransferSendRequest        // field 2
	Receive     *FileTransferReceiveRequest     // field 3
	Create      *FileDirCreate                  // field 4
	RemoveDir   *FileRemoveDir                  // field 5
	RemoveFile  *FileRemoveFile                 // field 6
	Cancel      *FileTransferCancel             // field 8
	SendConfirm *FileTransferSendConfirmRequest // field 9
	Rename      *FileRename                     // field 10
}

type FileTransferBlock struct {
	ID         int32  // field 1
	FileNum    int32  // field 2 (sint32)
	Data       []byte // field 3
	Compressed bool   // field 4
	BlkID      uint32 // field 5
}

type FileTransferError struct {
	ID      int32  // field 1
	Error   string // field 2
	FileNum int32  // field 3 (sint32)
}

type FileTransferDone struct {
	ID      int32 // field 1
	FileNum int32 // field 2 (sint32)
}

type FileTransferDigest struct {
	ID              int32  // field 1
	FileNum         int32  // field 2 (sint32)
	LastModified    uint64 // field 3
	FileSize        uint64 // field 4
	IsUpload        bool   // field 5
	IsIdentical     bool   // field 6
	TransferredSize uint64 // field 7
	IsResume        bool   // field 8
}

type FileResponse struct {
	Dir    *FileDirectory      // field 1
	Block  *FileTransferBlock  // field 2
	Error  *FileTransferError  // field 3
	Done   *FileTransferDone   // field 4
	Digest *FileTransferDigest // field 5
}

type ChatMessage struct {
	Text string // field 1
}

type SwitchDisplay struct {
	Display int32 // field 1
	X       int32 // field 2 (sint32)
	Y       int32 // field 3 (sint32)
	Width   int32 // field 4
	Height  int32 // field 5
}

type SupportedDecoding struct {
	AbilityVP9  int32 // field 1
	AbilityH264 int32 // field 2
	AbilityH265 int32 // field 3
	Prefer      int32 // field 4 (0=Auto, 1=VP9, 2=H264, 3=H265, 4=VP8, 5=AV1)
	AbilityVP8  int32 // field 5
	AbilityAV1  int32 // field 6
}

type OptionMessage struct {
	ImageQuality       int32              // field 1 (2=Low, 3=Balanced, 4=Best)
	CustomImageQuality int32              // field 6 (10..100)
	SupportedDecoding  *SupportedDecoding // field 10
	CustomFPS          int32              // field 11 (1..60)
}

type Misc struct {
	ChatMessage   *ChatMessage   // field 4
	SwitchDisplay *SwitchDisplay // field 5
	Option        *OptionMessage // field 7
	CloseReason   string         // field 9
	RefreshVideo  bool           // field 10
	VideoReceived bool           // field 12
}

type ScreenshotRequest struct {
	Display int32  // field 1
	SID     string // field 2
}

type ScreenshotResponse struct {
	SID  string // field 1
	Msg  string // field 2
	Data []byte // field 3
}

// --- Encoding ---

func (m *Message) Marshal() []byte {
	var b []byte
	if m == nil {
		return b
	}
	if m.SignedId != nil {
		b = AppendMessage(b, 3, m.SignedId.Marshal())
	} else if m.PublicKey != nil {
		b = AppendMessage(b, 4, m.PublicKey.Marshal())
	} else if m.TestDelay != nil {
		b = AppendMessage(b, 5, m.TestDelay.Marshal())
	} else if m.VideoFrame != nil {
		b = AppendMessage(b, 6, m.VideoFrame.Marshal())
	} else if m.LoginRequest != nil {
		b = AppendMessage(b, 7, m.LoginRequest.Marshal())
	} else if m.LoginResponse != nil {
		b = AppendMessage(b, 8, m.LoginResponse.Marshal())
	} else if m.Hash != nil {
		b = AppendMessage(b, 9, m.Hash.Marshal())
	} else if m.MouseEvent != nil {
		b = AppendMessage(b, 10, m.MouseEvent.Marshal())
	} else if m.KeyEvent != nil {
		b = AppendMessage(b, 15, m.KeyEvent.Marshal())
	} else if m.Clipboard != nil {
		b = AppendMessage(b, 16, m.Clipboard.Marshal())
	} else if m.FileAction != nil {
		b = AppendMessage(b, 17, m.FileAction.Marshal())
	} else if m.FileResponse != nil {
		b = AppendMessage(b, 18, m.FileResponse.Marshal())
	} else if m.Misc != nil {
		b = AppendMessage(b, 19, m.Misc.Marshal())
	} else if m.PeerInfo != nil {
		b = AppendMessage(b, 25, m.PeerInfo.Marshal())
	} else if m.ScreenshotRequest != nil {
		b = AppendMessage(b, 29, m.ScreenshotRequest.Marshal())
	} else if m.ScreenshotResponse != nil {
		b = AppendMessage(b, 30, m.ScreenshotResponse.Marshal())
	}
	return b
}

func (s *SignedId) Marshal() []byte {
	return AppendBytes(nil, 1, s.ID)
}

func (p *PublicKey) Marshal() []byte {
	var b []byte
	b = AppendBytes(b, 1, p.AsymmetricValue)
	b = AppendBytes(b, 2, p.SymmetricValue)
	b = AppendUint32(b, 3, p.KxVersion)
	return b
}

func (t *TestDelay) Marshal() []byte {
	var b []byte
	b = AppendInt64(b, 1, t.Time)
	b = AppendBool(b, 2, t.FromClient)
	b = AppendUint32(b, 3, t.LastDelay)
	b = AppendUint32(b, 4, t.TargetBitrate)
	return b
}

func (f *EncodedVideoFrame) Marshal() []byte {
	var b []byte
	b = AppendBytes(b, 1, f.Data)
	b = AppendBool(b, 2, f.Key)
	b = AppendInt64(b, 3, f.Pts)
	return b
}

func (fs *EncodedVideoFrames) Marshal() []byte {
	var b []byte
	for _, f := range fs.Frames {
		if f != nil {
			b = AppendMessage(b, 1, f.Marshal())
		}
	}
	return b
}

func (r *RGB) Marshal() []byte {
	return AppendBool(nil, 1, r.Compress)
}

func (v *VideoFrame) Marshal() []byte {
	var b []byte
	if v.VP9s != nil {
		b = AppendMessage(b, 6, v.VP9s.Marshal())
	} else if v.RGB != nil {
		b = AppendMessage(b, 7, v.RGB.Marshal())
	} else if v.H264s != nil {
		b = AppendMessage(b, 10, v.H264s.Marshal())
	} else if v.H265s != nil {
		b = AppendMessage(b, 11, v.H265s.Marshal())
	} else if v.VP8s != nil {
		b = AppendMessage(b, 12, v.VP8s.Marshal())
	} else if v.AV1s != nil {
		b = AppendMessage(b, 13, v.AV1s.Marshal())
	} else if v.JPEGs != nil {
		b = AppendMessage(b, 15, v.JPEGs.Marshal())
	}
	b = AppendInt32(b, 14, v.Display)
	return b
}

func (d *DisplayInfo) Marshal() []byte {
	var b []byte
	b = AppendSint32(b, 1, d.X)
	b = AppendSint32(b, 2, d.Y)
	b = AppendInt32(b, 3, d.Width)
	b = AppendInt32(b, 4, d.Height)
	b = AppendString(b, 5, d.Name)
	b = AppendBool(b, 6, d.Online)
	b = AppendBool(b, 7, d.CursorEmbedded)
	b = AppendDouble(b, 9, d.Scale)
	return b
}

func (p *PeerInfo) Marshal() []byte {
	var b []byte
	b = AppendString(b, 1, p.Username)
	b = AppendString(b, 2, p.Hostname)
	b = AppendString(b, 3, p.Platform)
	for _, d := range p.Displays {
		if d != nil {
			b = AppendMessage(b, 4, d.Marshal())
		}
	}
	b = AppendInt32(b, 5, p.CurrentDisplay)
	b = AppendBool(b, 6, p.SasEnabled)
	b = AppendString(b, 7, p.Version)
	return b
}

func (f *FileTransferMode) Marshal() []byte {
	var b []byte
	b = AppendString(b, 1, f.Dir)
	b = AppendBool(b, 2, f.ShowHidden)
	return b
}

func (s *SupportedDecoding) Marshal() []byte {
	var b []byte
	b = AppendInt32(b, 1, s.AbilityVP9)
	b = AppendInt32(b, 2, s.AbilityH264)
	b = AppendInt32(b, 3, s.AbilityH265)
	b = AppendInt32(b, 4, s.Prefer)
	b = AppendInt32(b, 5, s.AbilityVP8)
	b = AppendInt32(b, 6, s.AbilityAV1)
	return b
}

func (o *OptionMessage) Marshal() []byte {
	var b []byte
	b = AppendInt32(b, 1, o.ImageQuality)
	b = AppendInt32(b, 6, o.CustomImageQuality)
	if o.SupportedDecoding != nil {
		b = AppendMessage(b, 10, o.SupportedDecoding.Marshal())
	}
	b = AppendInt32(b, 11, o.CustomFPS)
	return b
}

func (l *LoginRequest) Marshal() []byte {
	var b []byte
	b = AppendString(b, 1, l.Username)
	b = AppendBytes(b, 2, l.Password)
	b = AppendString(b, 4, l.MyID)
	b = AppendString(b, 5, l.MyName)
	if l.Option != nil {
		b = AppendMessage(b, 6, l.Option.Marshal())
	}
	if l.FileTransfer != nil {
		b = AppendMessage(b, 7, l.FileTransfer.Marshal())
	}
	b = AppendBool(b, 9, l.VideoAckRequired)
	b = AppendUint64(b, 10, l.SessionID)
	b = AppendString(b, 11, l.Version)
	b = AppendString(b, 13, l.MyPlatform)
	return b
}

func (l *LoginResponse) Marshal() []byte {
	var b []byte
	if l.Error != "" {
		b = AppendString(b, 1, l.Error)
	} else if l.PeerInfo != nil {
		b = AppendMessage(b, 2, l.PeerInfo.Marshal())
	}
	return b
}

func (h *Hash) Marshal() []byte {
	var b []byte
	b = AppendString(b, 1, h.Salt)
	b = AppendString(b, 2, h.Challenge)
	return b
}

func (m *MouseEvent) Marshal() []byte {
	var b []byte
	b = AppendInt32(b, 1, m.Mask)
	b = AppendSint32(b, 2, m.X)
	b = AppendSint32(b, 3, m.Y)
	for _, mod := range m.Modifiers {
		b = AppendInt32Explicit(b, 4, int32(mod))
	}
	return b
}

func (k *KeyEvent) Marshal() []byte {
	var b []byte
	b = AppendBool(b, 1, k.Down)
	b = AppendBool(b, 2, k.Press)
	if k.HasControl || k.ControlKey != ControlKeyUnknown {
		b = AppendInt32Explicit(b, 3, int32(k.ControlKey))
	} else if k.HasChr || k.Chr != 0 {
		b = AppendTag(b, 4, WireVarint)
		b = AppendVarint(b, uint64(k.Chr))
	} else if k.HasUnicode || k.Unicode != 0 {
		b = AppendTag(b, 5, WireVarint)
		b = AppendVarint(b, uint64(k.Unicode))
	} else if k.Seq != "" {
		b = AppendString(b, 6, k.Seq)
	}
	for _, mod := range k.Modifiers {
		b = AppendInt32Explicit(b, 8, int32(mod))
	}
	b = AppendInt32(b, 9, int32(k.Mode))
	return b
}

func (c *Clipboard) Marshal() []byte {
	var b []byte
	b = AppendBool(b, 1, c.Compress)
	b = AppendBytes(b, 2, c.Content)
	b = AppendInt32(b, 3, c.Width)
	b = AppendInt32(b, 4, c.Height)
	b = AppendInt32(b, 5, int32(c.Format))
	return b
}

func (e *FileEntry) Marshal() []byte {
	var b []byte
	b = AppendInt32(b, 1, int32(e.EntryType))
	b = AppendString(b, 2, e.Name)
	b = AppendBool(b, 3, e.IsHidden)
	b = AppendUint64(b, 4, e.Size)
	b = AppendUint64(b, 5, e.ModifiedTime)
	return b
}

func (d *FileDirectory) Marshal() []byte {
	var b []byte
	b = AppendInt32(b, 1, d.ID)
	b = AppendString(b, 2, d.Path)
	for _, e := range d.Entries {
		if e != nil {
			b = AppendMessage(b, 3, e.Marshal())
		}
	}
	return b
}

func (a *FileAction) Marshal() []byte {
	var b []byte
	if a.ReadDir != nil {
		var sub []byte
		sub = AppendString(sub, 1, a.ReadDir.Path)
		sub = AppendBool(sub, 2, a.ReadDir.IncludeHidden)
		b = AppendMessage(b, 1, sub)
	} else if a.Send != nil {
		var sub []byte
		sub = AppendInt32(sub, 1, a.Send.ID)
		sub = AppendString(sub, 2, a.Send.Path)
		sub = AppendBool(sub, 3, a.Send.IncludeHidden)
		sub = AppendInt32(sub, 4, a.Send.FileNum)
		b = AppendMessage(b, 2, sub)
	} else if a.Receive != nil {
		var sub []byte
		sub = AppendInt32(sub, 1, a.Receive.ID)
		sub = AppendString(sub, 2, a.Receive.Path)
		for _, f := range a.Receive.Files {
			if f != nil {
				sub = AppendMessage(sub, 3, f.Marshal())
			}
		}
		sub = AppendInt32(sub, 4, a.Receive.FileNum)
		sub = AppendUint64(sub, 5, a.Receive.TotalSize)
		b = AppendMessage(b, 3, sub)
	} else if a.Create != nil {
		var sub []byte
		sub = AppendInt32(sub, 1, a.Create.ID)
		sub = AppendString(sub, 2, a.Create.Path)
		b = AppendMessage(b, 4, sub)
	} else if a.RemoveDir != nil {
		var sub []byte
		sub = AppendInt32(sub, 1, a.RemoveDir.ID)
		sub = AppendString(sub, 2, a.RemoveDir.Path)
		sub = AppendBool(sub, 3, a.RemoveDir.Recursive)
		b = AppendMessage(b, 5, sub)
	} else if a.RemoveFile != nil {
		var sub []byte
		sub = AppendInt32(sub, 1, a.RemoveFile.ID)
		sub = AppendString(sub, 2, a.RemoveFile.Path)
		sub = AppendSint32(sub, 3, a.RemoveFile.FileNum)
		b = AppendMessage(b, 6, sub)
	} else if a.Cancel != nil {
		b = AppendMessage(b, 8, AppendInt32(nil, 1, a.Cancel.ID))
	} else if a.SendConfirm != nil {
		var sub []byte
		sub = AppendInt32(sub, 1, a.SendConfirm.ID)
		sub = AppendSint32(sub, 2, a.SendConfirm.FileNum)
		if a.SendConfirm.Skip {
			sub = AppendBoolExplicit(sub, 3, true)
		} else {
			sub = AppendTag(sub, 4, WireVarint)
			sub = AppendVarint(sub, uint64(a.SendConfirm.OffsetBlk))
		}
		b = AppendMessage(b, 9, sub)
	} else if a.Rename != nil {
		var sub []byte
		sub = AppendInt32(sub, 1, a.Rename.ID)
		sub = AppendString(sub, 2, a.Rename.Path)
		sub = AppendString(sub, 3, a.Rename.NewName)
		b = AppendMessage(b, 10, sub)
	}
	return b
}

func (r *FileResponse) Marshal() []byte {
	var b []byte
	if r.Dir != nil {
		b = AppendMessage(b, 1, r.Dir.Marshal())
	} else if r.Block != nil {
		var sub []byte
		sub = AppendInt32(sub, 1, r.Block.ID)
		sub = AppendSint32(sub, 2, r.Block.FileNum)
		sub = AppendBytes(sub, 3, r.Block.Data)
		sub = AppendBool(sub, 4, r.Block.Compressed)
		sub = AppendUint32(sub, 5, r.Block.BlkID)
		b = AppendMessage(b, 2, sub)
	} else if r.Error != nil {
		var sub []byte
		sub = AppendInt32(sub, 1, r.Error.ID)
		sub = AppendString(sub, 2, r.Error.Error)
		sub = AppendSint32(sub, 3, r.Error.FileNum)
		b = AppendMessage(b, 3, sub)
	} else if r.Done != nil {
		var sub []byte
		sub = AppendInt32(sub, 1, r.Done.ID)
		sub = AppendSint32(sub, 2, r.Done.FileNum)
		b = AppendMessage(b, 4, sub)
	} else if r.Digest != nil {
		var sub []byte
		sub = AppendInt32(sub, 1, r.Digest.ID)
		sub = AppendSint32(sub, 2, r.Digest.FileNum)
		sub = AppendUint64(sub, 3, r.Digest.LastModified)
		sub = AppendUint64(sub, 4, r.Digest.FileSize)
		sub = AppendBool(sub, 5, r.Digest.IsUpload)
		sub = AppendBool(sub, 6, r.Digest.IsIdentical)
		sub = AppendUint64(sub, 7, r.Digest.TransferredSize)
		sub = AppendBool(sub, 8, r.Digest.IsResume)
		b = AppendMessage(b, 5, sub)
	}
	return b
}

func (m *Misc) Marshal() []byte {
	var b []byte
	if m.ChatMessage != nil {
		b = AppendMessage(b, 4, AppendString(nil, 1, m.ChatMessage.Text))
	} else if m.SwitchDisplay != nil {
		var sub []byte
		sub = AppendInt32(sub, 1, m.SwitchDisplay.Display)
		sub = AppendSint32(sub, 2, m.SwitchDisplay.X)
		sub = AppendSint32(sub, 3, m.SwitchDisplay.Y)
		sub = AppendInt32(sub, 4, m.SwitchDisplay.Width)
		sub = AppendInt32(sub, 5, m.SwitchDisplay.Height)
		b = AppendMessage(b, 5, sub)
	} else if m.Option != nil {
		b = AppendMessage(b, 7, m.Option.Marshal())
	} else if m.CloseReason != "" {
		b = AppendString(b, 9, m.CloseReason)
	} else if m.RefreshVideo {
		b = AppendBoolExplicit(b, 10, true)
	} else if m.VideoReceived {
		b = AppendBoolExplicit(b, 12, true)
	}
	return b
}

func (s *ScreenshotRequest) Marshal() []byte {
	var b []byte
	b = AppendInt32(b, 1, s.Display)
	b = AppendString(b, 2, s.SID)
	return b
}

func (s *ScreenshotResponse) Marshal() []byte {
	var b []byte
	b = AppendString(b, 1, s.SID)
	b = AppendString(b, 2, s.Msg)
	b = AppendBytes(b, 3, s.Data)
	return b
}

// --- Decoding ---

func UnmarshalMessage(data []byte) (*Message, error) {
	msg := &Message{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 3 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			si, err := unmarshalSignedId(raw)
			if err != nil {
				return nil, err
			}
			msg.SignedId = si
			data = data[m:]
		case field == 4 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			pk, err := unmarshalPublicKey(raw)
			if err != nil {
				return nil, err
			}
			msg.PublicKey = pk
			data = data[m:]
		case field == 5 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			td, err := unmarshalTestDelay(raw)
			if err != nil {
				return nil, err
			}
			msg.TestDelay = td
			data = data[m:]
		case field == 6 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			vf, err := unmarshalVideoFrame(raw)
			if err != nil {
				return nil, err
			}
			msg.VideoFrame = vf
			data = data[m:]
		case field == 7 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			lr, err := unmarshalLoginRequest(raw)
			if err != nil {
				return nil, err
			}
			msg.LoginRequest = lr
			data = data[m:]
		case field == 8 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			lr, err := unmarshalLoginResponse(raw)
			if err != nil {
				return nil, err
			}
			msg.LoginResponse = lr
			data = data[m:]
		case field == 9 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			h, err := unmarshalHash(raw)
			if err != nil {
				return nil, err
			}
			msg.Hash = h
			data = data[m:]
		case field == 10 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			me, err := unmarshalMouseEvent(raw)
			if err != nil {
				return nil, err
			}
			msg.MouseEvent = me
			data = data[m:]
		case field == 15 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			ke, err := unmarshalKeyEvent(raw)
			if err != nil {
				return nil, err
			}
			msg.KeyEvent = ke
			data = data[m:]
		case field == 16 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			cb, err := unmarshalClipboard(raw)
			if err != nil {
				return nil, err
			}
			msg.Clipboard = cb
			data = data[m:]
		case field == 17 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			fa, err := unmarshalFileAction(raw)
			if err != nil {
				return nil, err
			}
			msg.FileAction = fa
			data = data[m:]
		case field == 18 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			fr, err := unmarshalFileResponse(raw)
			if err != nil {
				return nil, err
			}
			msg.FileResponse = fr
			data = data[m:]
		case field == 19 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			mi, err := unmarshalMisc(raw)
			if err != nil {
				return nil, err
			}
			msg.Misc = mi
			data = data[m:]
		case field == 25 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			pi, err := unmarshalPeerInfo(raw)
			if err != nil {
				return nil, err
			}
			msg.PeerInfo = pi
			data = data[m:]
		case field == 29 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			sr, err := unmarshalScreenshotRequest(raw)
			if err != nil {
				return nil, err
			}
			msg.ScreenshotRequest = sr
			data = data[m:]
		case field == 30 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			sr, err := unmarshalScreenshotResponse(raw)
			if err != nil {
				return nil, err
			}
			msg.ScreenshotResponse = sr
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return msg, nil
}

func unmarshalSignedId(data []byte) (*SignedId, error) {
	out := &SignedId{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		if field == 1 && wt == WireBytes {
			v, m, err := ConsumeBytes(data)
			if err != nil {
				return nil, err
			}
			out.ID = v
			data = data[m:]
		} else {
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalPublicKey(data []byte) (*PublicKey, error) {
	out := &PublicKey{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireBytes:
			v, m, err := ConsumeBytes(data)
			if err != nil {
				return nil, err
			}
			out.AsymmetricValue = v
			data = data[m:]
		case field == 2 && wt == WireBytes:
			v, m, err := ConsumeBytes(data)
			if err != nil {
				return nil, err
			}
			out.SymmetricValue = v
			data = data[m:]
		case field == 3 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.KxVersion = uint32(v)
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalTestDelay(data []byte) (*TestDelay, error) {
	out := &TestDelay{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Time = int64(v)
			data = data[m:]
		case field == 2 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.FromClient = v != 0
			data = data[m:]
		case field == 3 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.LastDelay = uint32(v)
			data = data[m:]
		case field == 4 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.TargetBitrate = uint32(v)
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalEncodedVideoFrame(data []byte) (*EncodedVideoFrame, error) {
	out := &EncodedVideoFrame{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireBytes:
			v, m, err := ConsumeBytes(data)
			if err != nil {
				return nil, err
			}
			out.Data = v
			data = data[m:]
		case field == 2 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Key = v != 0
			data = data[m:]
		case field == 3 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Pts = int64(v)
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalEncodedVideoFrames(data []byte) (*EncodedVideoFrames, error) {
	out := &EncodedVideoFrames{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		if field == 1 && wt == WireBytes {
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			f, err := unmarshalEncodedVideoFrame(raw)
			if err != nil {
				return nil, err
			}
			out.Frames = append(out.Frames, f)
			data = data[m:]
		} else {
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalVideoFrame(data []byte) (*VideoFrame, error) {
	out := &VideoFrame{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 6 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			fs, err := unmarshalEncodedVideoFrames(raw)
			if err != nil {
				return nil, err
			}
			out.VP9s = fs
			data = data[m:]
		case field == 7 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			rgb := &RGB{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				if f2 == 1 && w2 == WireVarint {
					v, m2, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rgb.Compress = v != 0
					raw = raw[m2:]
				} else {
					m2, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[m2:]
				}
			}
			out.RGB = rgb
			data = data[m:]
		case field == 10 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			fs, err := unmarshalEncodedVideoFrames(raw)
			if err != nil {
				return nil, err
			}
			out.H264s = fs
			data = data[m:]
		case field == 11 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			fs, err := unmarshalEncodedVideoFrames(raw)
			if err != nil {
				return nil, err
			}
			out.H265s = fs
			data = data[m:]
		case field == 12 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			fs, err := unmarshalEncodedVideoFrames(raw)
			if err != nil {
				return nil, err
			}
			out.VP8s = fs
			data = data[m:]
		case field == 13 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			fs, err := unmarshalEncodedVideoFrames(raw)
			if err != nil {
				return nil, err
			}
			out.AV1s = fs
			data = data[m:]
		case field == 14 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Display = int32(v)
			data = data[m:]
		case field == 15 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			fs, err := unmarshalEncodedVideoFrames(raw)
			if err != nil {
				return nil, err
			}
			out.JPEGs = fs
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalDisplayInfo(data []byte) (*DisplayInfo, error) {
	out := &DisplayInfo{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.X = DecodeSint32(v)
			data = data[m:]
		case field == 2 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Y = DecodeSint32(v)
			data = data[m:]
		case field == 3 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Width = int32(v)
			data = data[m:]
		case field == 4 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Height = int32(v)
			data = data[m:]
		case field == 5 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Name = v
			data = data[m:]
		case field == 6 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Online = v != 0
			data = data[m:]
		case field == 7 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.CursorEmbedded = v != 0
			data = data[m:]
		case field == 9 && wt == WireFixed64:
			v, m, err := ConsumeDouble(data)
			if err != nil {
				return nil, err
			}
			out.Scale = v
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalPeerInfo(data []byte) (*PeerInfo, error) {
	out := &PeerInfo{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Username = v
			data = data[m:]
		case field == 2 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Hostname = v
			data = data[m:]
		case field == 3 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Platform = v
			data = data[m:]
		case field == 4 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			d, err := unmarshalDisplayInfo(raw)
			if err != nil {
				return nil, err
			}
			out.Displays = append(out.Displays, d)
			data = data[m:]
		case field == 5 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.CurrentDisplay = int32(v)
			data = data[m:]
		case field == 6 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.SasEnabled = v != 0
			data = data[m:]
		case field == 7 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Version = v
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalLoginRequest(data []byte) (*LoginRequest, error) {
	out := &LoginRequest{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Username = v
			data = data[m:]
		case field == 2 && wt == WireBytes:
			v, m, err := ConsumeBytes(data)
			if err != nil {
				return nil, err
			}
			out.Password = v
			data = data[m:]
		case field == 4 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.MyID = v
			data = data[m:]
		case field == 5 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.MyName = v
			data = data[m:]
		case field == 7 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			ft := &FileTransferMode{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				if f2 == 1 && w2 == WireBytes {
					s, m2, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					ft.Dir = s
					raw = raw[m2:]
				} else if f2 == 2 && w2 == WireVarint {
					v, m2, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					ft.ShowHidden = v != 0
					raw = raw[m2:]
				} else {
					m2, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[m2:]
				}
			}
			out.FileTransfer = ft
			data = data[m:]
		case field == 9 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.VideoAckRequired = v != 0
			data = data[m:]
		case field == 10 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.SessionID = v
			data = data[m:]
		case field == 11 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Version = v
			data = data[m:]
		case field == 13 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.MyPlatform = v
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalLoginResponse(data []byte) (*LoginResponse, error) {
	out := &LoginResponse{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Error = v
			data = data[m:]
		case field == 2 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			pi, err := unmarshalPeerInfo(raw)
			if err != nil {
				return nil, err
			}
			out.PeerInfo = pi
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalHash(data []byte) (*Hash, error) {
	out := &Hash{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Salt = v
			data = data[m:]
		case field == 2 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Challenge = v
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalMouseEvent(data []byte) (*MouseEvent, error) {
	out := &MouseEvent{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Mask = int32(v)
			data = data[m:]
		case field == 2 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.X = DecodeSint32(v)
			data = data[m:]
		case field == 3 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Y = DecodeSint32(v)
			data = data[m:]
		case field == 4 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Modifiers = append(out.Modifiers, ControlKey(v))
			data = data[m:]
		case field == 4 && wt == WireBytes: // packed repeated enum
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			for len(raw) > 0 {
				v, k, err := ConsumeVarint(raw)
				if err != nil {
					return nil, err
				}
				out.Modifiers = append(out.Modifiers, ControlKey(v))
				raw = raw[k:]
			}
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalKeyEvent(data []byte) (*KeyEvent, error) {
	out := &KeyEvent{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Down = v != 0
			data = data[m:]
		case field == 2 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Press = v != 0
			data = data[m:]
		case field == 3 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.ControlKey = ControlKey(v)
			out.HasControl = true
			data = data[m:]
		case field == 4 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Chr = uint32(v)
			out.HasChr = true
			data = data[m:]
		case field == 5 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Unicode = uint32(v)
			out.HasUnicode = true
			data = data[m:]
		case field == 6 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Seq = v
			data = data[m:]
		case field == 8 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Modifiers = append(out.Modifiers, ControlKey(v))
			data = data[m:]
		case field == 8 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			for len(raw) > 0 {
				v, k, err := ConsumeVarint(raw)
				if err != nil {
					return nil, err
				}
				out.Modifiers = append(out.Modifiers, ControlKey(v))
				raw = raw[k:]
			}
			data = data[m:]
		case field == 9 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Mode = KeyboardMode(v)
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalClipboard(data []byte) (*Clipboard, error) {
	out := &Clipboard{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Compress = v != 0
			data = data[m:]
		case field == 2 && wt == WireBytes:
			v, m, err := ConsumeBytes(data)
			if err != nil {
				return nil, err
			}
			out.Content = v
			data = data[m:]
		case field == 3 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Width = int32(v)
			data = data[m:]
		case field == 4 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Height = int32(v)
			data = data[m:]
		case field == 5 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Format = ClipboardFormat(v)
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalFileEntry(data []byte) (*FileEntry, error) {
	out := &FileEntry{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.EntryType = FileType(v)
			data = data[m:]
		case field == 2 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Name = v
			data = data[m:]
		case field == 3 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.IsHidden = v != 0
			data = data[m:]
		case field == 4 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Size = v
			data = data[m:]
		case field == 5 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.ModifiedTime = v
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalFileDirectory(data []byte) (*FileDirectory, error) {
	out := &FileDirectory{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.ID = int32(v)
			data = data[m:]
		case field == 2 && wt == WireBytes:
			v, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Path = v
			data = data[m:]
		case field == 3 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			e, err := unmarshalFileEntry(raw)
			if err != nil {
				return nil, err
			}
			out.Entries = append(out.Entries, e)
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalFileAction(data []byte) (*FileAction, error) {
	out := &FileAction{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		if wt != WireBytes {
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
			continue
		}
		raw, m, err := ConsumeBytesView(data)
		if err != nil {
			return nil, err
		}
		data = data[m:]
		switch field {
		case 1:
			rd := &ReadDir{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				if f2 == 1 && w2 == WireBytes {
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rd.Path = s
					raw = raw[k:]
				} else if f2 == 2 && w2 == WireVarint {
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rd.IncludeHidden = v != 0
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.ReadDir = rd
		case 2:
			sr := &FileTransferSendRequest{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					sr.ID = int32(v)
					raw = raw[k:]
				case f2 == 2 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					sr.Path = s
					raw = raw[k:]
				case f2 == 3 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					sr.IncludeHidden = v != 0
					raw = raw[k:]
				case f2 == 4 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					sr.FileNum = int32(v)
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.Send = sr
		case 3:
			rr := &FileTransferReceiveRequest{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rr.ID = int32(v)
					raw = raw[k:]
				case f2 == 2 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rr.Path = s
					raw = raw[k:]
				case f2 == 3 && w2 == WireBytes:
					eraw, k, err := ConsumeBytesView(raw)
					if err != nil {
						return nil, err
					}
					fe, err := unmarshalFileEntry(eraw)
					if err != nil {
						return nil, err
					}
					rr.Files = append(rr.Files, fe)
					raw = raw[k:]
				case f2 == 4 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rr.FileNum = int32(v)
					raw = raw[k:]
				case f2 == 5 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rr.TotalSize = v
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.Receive = rr
		case 4:
			dc := &FileDirCreate{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				if f2 == 1 && w2 == WireVarint {
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					dc.ID = int32(v)
					raw = raw[k:]
				} else if f2 == 2 && w2 == WireBytes {
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					dc.Path = s
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.Create = dc
		case 5:
			rd := &FileRemoveDir{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				if f2 == 1 && w2 == WireVarint {
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rd.ID = int32(v)
					raw = raw[k:]
				} else if f2 == 2 && w2 == WireBytes {
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rd.Path = s
					raw = raw[k:]
				} else if f2 == 3 && w2 == WireVarint {
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rd.Recursive = v != 0
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.RemoveDir = rd
		case 6:
			rf := &FileRemoveFile{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				if f2 == 1 && w2 == WireVarint {
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rf.ID = int32(v)
					raw = raw[k:]
				} else if f2 == 2 && w2 == WireBytes {
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rf.Path = s
					raw = raw[k:]
				} else if f2 == 3 && w2 == WireVarint {
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rf.FileNum = DecodeSint32(v)
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.RemoveFile = rf
		case 8:
			fc := &FileTransferCancel{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				if f2 == 1 && w2 == WireVarint {
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					fc.ID = int32(v)
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.Cancel = fc
		case 9:
			sc := &FileTransferSendConfirmRequest{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					sc.ID = int32(v)
					raw = raw[k:]
				case f2 == 2 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					sc.FileNum = DecodeSint32(v)
					raw = raw[k:]
				case f2 == 3 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					sc.Skip = v != 0
					raw = raw[k:]
				case f2 == 4 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					sc.OffsetBlk = uint32(v)
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.SendConfirm = sc
		case 10:
			rn := &FileRename{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				if f2 == 1 && w2 == WireVarint {
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rn.ID = int32(v)
					raw = raw[k:]
				} else if f2 == 2 && w2 == WireBytes {
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rn.Path = s
					raw = raw[k:]
				} else if f2 == 3 && w2 == WireBytes {
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rn.NewName = s
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.Rename = rn
		}
	}
	return out, nil
}

func unmarshalFileResponse(data []byte) (*FileResponse, error) {
	out := &FileResponse{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		if wt != WireBytes {
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
			continue
		}
		raw, m, err := ConsumeBytesView(data)
		if err != nil {
			return nil, err
		}
		data = data[m:]
		switch field {
		case 1:
			dir, err := unmarshalFileDirectory(raw)
			if err != nil {
				return nil, err
			}
			out.Dir = dir
		case 2:
			blk := &FileTransferBlock{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					blk.ID = int32(v)
					raw = raw[k:]
				case f2 == 2 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					blk.FileNum = DecodeSint32(v)
					raw = raw[k:]
				case f2 == 3 && w2 == WireBytes:
					v, k, err := ConsumeBytes(raw)
					if err != nil {
						return nil, err
					}
					blk.Data = v
					raw = raw[k:]
				case f2 == 4 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					blk.Compressed = v != 0
					raw = raw[k:]
				case f2 == 5 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					blk.BlkID = uint32(v)
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.Block = blk
		case 3:
			fe := &FileTransferError{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					fe.ID = int32(v)
					raw = raw[k:]
				case f2 == 2 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					fe.Error = s
					raw = raw[k:]
				case f2 == 3 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					fe.FileNum = DecodeSint32(v)
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.Error = fe
		case 4:
			fd := &FileTransferDone{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					fd.ID = int32(v)
					raw = raw[k:]
				case f2 == 2 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					fd.FileNum = DecodeSint32(v)
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.Done = fd
		case 5:
			dg := &FileTransferDigest{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					dg.ID = int32(v)
					raw = raw[k:]
				case f2 == 2 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					dg.FileNum = DecodeSint32(v)
					raw = raw[k:]
				case f2 == 3 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					dg.LastModified = v
					raw = raw[k:]
				case f2 == 4 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					dg.FileSize = v
					raw = raw[k:]
				case f2 == 5 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					dg.IsUpload = v != 0
					raw = raw[k:]
				case f2 == 6 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					dg.IsIdentical = v != 0
					raw = raw[k:]
				case f2 == 7 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					dg.TransferredSize = v
					raw = raw[k:]
				case f2 == 8 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					dg.IsResume = v != 0
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.Digest = dg
		}
	}
	return out, nil
}

func unmarshalMisc(data []byte) (*Misc, error) {
	out := &Misc{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 4 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			cm := &ChatMessage{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				if f2 == 1 && w2 == WireBytes {
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					cm.Text = s
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.ChatMessage = cm
			data = data[m:]
		case field == 5 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			sd := &SwitchDisplay{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					sd.Display = int32(v)
					raw = raw[k:]
				case f2 == 2 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					sd.X = DecodeSint32(v)
					raw = raw[k:]
				case f2 == 3 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					sd.Y = DecodeSint32(v)
					raw = raw[k:]
				case f2 == 4 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					sd.Width = int32(v)
					raw = raw[k:]
				case f2 == 5 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					sd.Height = int32(v)
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.SwitchDisplay = sd
			data = data[m:]
		case field == 7 && wt == WireBytes:
			raw, m, err := ConsumeBytesView(data)
			if err != nil {
				return nil, err
			}
			opt := &OptionMessage{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					opt.ImageQuality = int32(v)
					raw = raw[k:]
				case f2 == 6 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					opt.CustomImageQuality = int32(v)
					raw = raw[k:]
				case f2 == 11 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					opt.CustomFPS = int32(v)
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			out.Option = opt
			data = data[m:]
		case field == 9 && wt == WireBytes:
			s, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.CloseReason = s
			data = data[m:]
		case field == 10 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.RefreshVideo = v != 0
			data = data[m:]
		case field == 12 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.VideoReceived = v != 0
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalScreenshotRequest(data []byte) (*ScreenshotRequest, error) {
	out := &ScreenshotRequest{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireVarint:
			v, m, err := ConsumeVarint(data)
			if err != nil {
				return nil, err
			}
			out.Display = int32(v)
			data = data[m:]
		case field == 2 && wt == WireBytes:
			s, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.SID = s
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}

func unmarshalScreenshotResponse(data []byte) (*ScreenshotResponse, error) {
	out := &ScreenshotResponse{}
	for len(data) > 0 {
		field, wt, n, err := ConsumeTag(data)
		if err != nil {
			return nil, err
		}
		data = data[n:]
		switch {
		case field == 1 && wt == WireBytes:
			s, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.SID = s
			data = data[m:]
		case field == 2 && wt == WireBytes:
			s, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.Msg = s
			data = data[m:]
		case field == 3 && wt == WireBytes:
			v, m, err := ConsumeBytes(data)
			if err != nil {
				return nil, err
			}
			out.Data = v
			data = data[m:]
		default:
			m, err := SkipField(data, wt)
			if err != nil {
				return nil, err
			}
			data = data[m:]
		}
	}
	return out, nil
}
