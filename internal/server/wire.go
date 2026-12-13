package server

import (
	"io"

	"godesk/internal/protocol"
	"godesk/internal/transport"
)

func readRendezvous(r io.Reader, maxLen int) (*protocol.RendezvousMessage, error) {
	payload, err := transport.ReadFrame(r, maxLen)
	if err != nil {
		return nil, err
	}
	return protocol.UnmarshalRendezvousMessage(payload)
}

func writeRendezvous(w io.Writer, msg *protocol.RendezvousMessage) error {
	return transport.WriteFrame(w, msg.Marshal())
}
