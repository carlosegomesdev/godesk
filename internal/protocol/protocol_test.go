package protocol

import (
	"bytes"
	"testing"
)

func TestSessionMessageRoundTrip(t *testing.T) {
	cases := []*Message{
		{
			Hash: &Hash{Salt: "abc123", Challenge: "xyz789"},
		},
		{
			LoginRequest: &LoginRequest{
				Username:   "123456789",
				Password:   []byte{1, 2, 3, 4, 5},
				MyID:       "987654321",
				MyName:     "GoDesk-Client",
				Version:    "1.5.5-godesk",
				MyPlatform: "windows",
			},
		},
		{
			LoginResponse: &LoginResponse{
				PeerInfo: &PeerInfo{
					Username: "carlos",
					Hostname: "WORKSTATION",
					Platform: "Windows",
					Version:  "1.5.5-godesk",
					Displays: []*DisplayInfo{
						{X: -1920, Y: 0, Width: 1920, Height: 1080, Name: "DISPLAY1", Online: true, Scale: 1.25},
					},
				},
			},
		},
		{
			MouseEvent: &MouseEvent{
				Mask: (MouseButtonLeft << 3) | MouseTypeDown,
				X:    -120,
				Y:    450,
			},
		},
		{
			KeyEvent: &KeyEvent{
				Down:       true,
				ControlKey: ControlKeyReturn,
				HasControl: true,
				Mode:       KeyboardModeLegacy,
			},
		},
		{
			VideoFrame: &VideoFrame{
				Display: 1,
				JPEGs: &EncodedVideoFrames{
					Frames: []*EncodedVideoFrame{
						{Data: []byte{0xFF, 0xD8, 0xFF, 0xD9}, Key: true, Pts: 42},
					},
				},
			},
		},
		{
			Misc: &Misc{
				ChatMessage: &ChatMessage{Text: "Teste de chat GoDesk"},
			},
		},
		{
			FileAction: &FileAction{
				SendConfirm: &FileTransferSendConfirmRequest{
					ID:        7,
					FileNum:   2,
					OffsetBlk: 1024,
				},
			},
		},
	}

	for i, orig := range cases {
		raw := orig.Marshal()
		got, err := UnmarshalMessage(raw)
		if err != nil {
			t.Fatalf("case %d: unmarshal failed: %v", i, err)
		}
		if !bytes.Equal(raw, got.Marshal()) {
			t.Fatalf("case %d: re-encoded bytes differ", i)
		}
	}

	// Verify signed zigzag coordinates on MouseEvent explicitly.
	meRaw := (&Message{MouseEvent: &MouseEvent{Mask: 9, X: -321, Y: -99}}).Marshal()
	meGot, err := UnmarshalMessage(meRaw)
	if err != nil || meGot.MouseEvent.X != -321 || meGot.MouseEvent.Y != -99 {
		t.Fatalf("zigzag MouseEvent failed: %+v err=%v", meGot.MouseEvent, err)
	}
}

func TestRendezvousMessageRoundTrip(t *testing.T) {
	orig := &RendezvousMessage{
		RequestRelay: &RequestRelay{
			ID:          "123456789",
			UUID:        "550e8400-e29b-41d4-a716-446655440000",
			RelayServer: "relay.example.com:21117",
			Secure:      true,
			ConnType:    ConnTypeDefault,
		},
	}
	raw := orig.Marshal()
	got, err := UnmarshalRendezvousMessage(raw)
	if err != nil {
		t.Fatalf("UnmarshalRendezvousMessage failed: %v", err)
	}
	if got.RequestRelay == nil || got.RequestRelay.UUID != orig.RequestRelay.UUID || !got.RequestRelay.Secure {
		t.Fatalf("RequestRelay mismatch: %+v", got.RequestRelay)
	}
}
