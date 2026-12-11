package protocol

type ConnType int32

const (
	ConnTypeDefault      ConnType = 0
	ConnTypeFileTransfer ConnType = 1
	ConnTypePortForward  ConnType = 2
	ConnTypeRDP          ConnType = 3
	ConnTypeViewCamera   ConnType = 4
	ConnTypeTerminal     ConnType = 5
)

type NatType int32

const (
	NatTypeUnknown    NatType = 0
	NatTypeAsymmetric NatType = 1
	NatTypeSymmetric  NatType = 2
)

type RegisterPkResult int32

const (
	RegisterPkOK              RegisterPkResult = 0
	RegisterPkUUIDMismatch    RegisterPkResult = 2
	RegisterPkIDExists        RegisterPkResult = 3
	RegisterPkTooFrequent     RegisterPkResult = 4
	RegisterPkInvalidIDFormat RegisterPkResult = 5
	RegisterPkNotSupport      RegisterPkResult = 6
	RegisterPkServerError     RegisterPkResult = 7
	RegisterPkNotDeployed     RegisterPkResult = 8
)

type PunchHoleFailure int32

const (
	PunchFailureIDNotExist      PunchHoleFailure = 0
	PunchFailureOffline         PunchHoleFailure = 2
	PunchFailureLicenseMismatch PunchHoleFailure = 3
	PunchFailureLicenseOveruse  PunchHoleFailure = 4
)

// IdPk carries a peer identifier and its ephemeral Curve25519 public key.
type IdPk struct {
	ID              string // field 1
	PK              []byte // field 2
	DTLSFingerprint string // field 3
	KxVersion       uint32 // field 4
}

func (p *IdPk) Marshal() []byte {
	var b []byte
	b = AppendString(b, 1, p.ID)
	b = AppendBytes(b, 2, p.PK)
	b = AppendString(b, 3, p.DTLSFingerprint)
	b = AppendUint32(b, 4, p.KxVersion)
	return b
}

func UnmarshalIdPk(data []byte) (*IdPk, error) {
	out := &IdPk{}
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
			out.ID = s
			data = data[m:]
		case field == 2 && wt == WireBytes:
			v, m, err := ConsumeBytes(data)
			if err != nil {
				return nil, err
			}
			out.PK = v
			data = data[m:]
		case field == 3 && wt == WireBytes:
			s, m, err := ConsumeString(data)
			if err != nil {
				return nil, err
			}
			out.DTLSFingerprint = s
			data = data[m:]
		case field == 4 && wt == WireVarint:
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

type RegisterPeer struct {
	ID     string // field 1
	Serial int32  // field 2
}

type RegisterPeerResponse struct {
	RequestPK bool // field 2
}

type RegisterPk struct {
	ID               string // field 1
	UUID             []byte // field 2
	PK               []byte // field 3
	OldID            string // field 4
	NoRegisterDevice bool   // field 5
}

type RegisterPkResponse struct {
	Result    RegisterPkResult // field 1
	KeepAlive int32            // field 2
}

type PunchHoleRequest struct {
	ID         string   // field 1
	NatType    NatType  // field 2
	LicenceKey string   // field 3
	ConnType   ConnType // field 4
	Token      string   // field 5
	Version    string   // field 6
	UDPPort    int32    // field 7
	ForceRelay bool     // field 8
	UPnPPort   int32    // field 9
}

type PunchHole struct {
	SocketAddr  []byte  // field 1
	RelayServer string  // field 2
	NatType     NatType // field 3
	UDPPort     int32   // field 4
	ForceRelay  bool    // field 5
}

type PunchHoleSent struct {
	SocketAddr  []byte  // field 1
	ID          string  // field 2
	RelayServer string  // field 3
	NatType     NatType // field 4
	Version     string  // field 5
}

type PunchHoleResponse struct {
	SocketAddr   []byte           // field 1
	PK           []byte           // field 2
	Failure      PunchHoleFailure // field 3
	HasFailure   bool
	RelayServer  string  // field 4
	NatType      NatType // field 5
	IsLocal      bool    // field 6
	OtherFailure string  // field 7
	IsUDP        bool    // field 9
}

type RequestRelay struct {
	ID          string   // field 1
	UUID        string   // field 2
	SocketAddr  []byte   // field 3
	RelayServer string   // field 4
	Secure      bool     // field 5
	LicenceKey  string   // field 6
	ConnType    ConnType // field 7
	Token       string   // field 8
}

type RelayResponse struct {
	SocketAddr   []byte // field 1
	UUID         string // field 2
	RelayServer  string // field 3
	ID           string // field 4 (oneof)
	PK           []byte // field 5 (oneof)
	RefuseReason string // field 6
	Version      string // field 7
}

type FetchLocalAddr struct {
	SocketAddr  []byte // field 1
	RelayServer string // field 2
}

type ConfigUpdate struct {
	Serial            int32    // field 1
	RendezvousServers []string // field 2
}

type KeyExchange struct {
	Keys    [][]byte // field 1
	Version uint32   // field 2
}

type TestNatRequest struct {
	Port int32 // field 1
}

type TestNatResponse struct {
	Port int32 // field 1
}

// RendezvousMessage is the top-level signaling envelope exchanged with the rendezvous server.
type RendezvousMessage struct {
	RegisterPeer         *RegisterPeer         // field 6
	RegisterPeerResponse *RegisterPeerResponse // field 7
	PunchHoleRequest     *PunchHoleRequest     // field 8
	PunchHole            *PunchHole            // field 9
	PunchHoleSent        *PunchHoleSent        // field 10
	PunchHoleResponse    *PunchHoleResponse    // field 11
	FetchLocalAddr       *FetchLocalAddr       // field 12
	ConfigUpdate         *ConfigUpdate         // field 14
	RegisterPk           *RegisterPk           // field 15
	RegisterPkResponse   *RegisterPkResponse   // field 16
	RequestRelay         *RequestRelay         // field 18
	RelayResponse        *RelayResponse        // field 19
	TestNatRequest       *TestNatRequest       // field 20
	TestNatResponse      *TestNatResponse      // field 21
	KeyExchange          *KeyExchange          // field 25
}

func (m *RendezvousMessage) Marshal() []byte {
	var b []byte
	if m == nil {
		return b
	}
	if m.RegisterPeer != nil {
		var sub []byte
		sub = AppendString(sub, 1, m.RegisterPeer.ID)
		sub = AppendInt32(sub, 2, m.RegisterPeer.Serial)
		b = AppendMessage(b, 6, sub)
	} else if m.RegisterPeerResponse != nil {
		b = AppendMessage(b, 7, AppendBool(nil, 2, m.RegisterPeerResponse.RequestPK))
	} else if m.PunchHoleRequest != nil {
		var sub []byte
		sub = AppendString(sub, 1, m.PunchHoleRequest.ID)
		sub = AppendInt32(sub, 2, int32(m.PunchHoleRequest.NatType))
		sub = AppendString(sub, 3, m.PunchHoleRequest.LicenceKey)
		sub = AppendInt32(sub, 4, int32(m.PunchHoleRequest.ConnType))
		sub = AppendString(sub, 5, m.PunchHoleRequest.Token)
		sub = AppendString(sub, 6, m.PunchHoleRequest.Version)
		sub = AppendInt32(sub, 7, m.PunchHoleRequest.UDPPort)
		sub = AppendBool(sub, 8, m.PunchHoleRequest.ForceRelay)
		sub = AppendInt32(sub, 9, m.PunchHoleRequest.UPnPPort)
		b = AppendMessage(b, 8, sub)
	} else if m.PunchHole != nil {
		var sub []byte
		sub = AppendBytes(sub, 1, m.PunchHole.SocketAddr)
		sub = AppendString(sub, 2, m.PunchHole.RelayServer)
		sub = AppendInt32(sub, 3, int32(m.PunchHole.NatType))
		sub = AppendInt32(sub, 4, m.PunchHole.UDPPort)
		sub = AppendBool(sub, 5, m.PunchHole.ForceRelay)
		b = AppendMessage(b, 9, sub)
	} else if m.PunchHoleSent != nil {
		var sub []byte
		sub = AppendBytes(sub, 1, m.PunchHoleSent.SocketAddr)
		sub = AppendString(sub, 2, m.PunchHoleSent.ID)
		sub = AppendString(sub, 3, m.PunchHoleSent.RelayServer)
		sub = AppendInt32(sub, 4, int32(m.PunchHoleSent.NatType))
		sub = AppendString(sub, 5, m.PunchHoleSent.Version)
		b = AppendMessage(b, 10, sub)
	} else if m.PunchHoleResponse != nil {
		var sub []byte
		sub = AppendBytes(sub, 1, m.PunchHoleResponse.SocketAddr)
		sub = AppendBytes(sub, 2, m.PunchHoleResponse.PK)
		if m.PunchHoleResponse.HasFailure {
			sub = AppendInt32Explicit(sub, 3, int32(m.PunchHoleResponse.Failure))
		}
		sub = AppendString(sub, 4, m.PunchHoleResponse.RelayServer)
		sub = AppendInt32(sub, 5, int32(m.PunchHoleResponse.NatType))
		sub = AppendBool(sub, 6, m.PunchHoleResponse.IsLocal)
		sub = AppendString(sub, 7, m.PunchHoleResponse.OtherFailure)
		sub = AppendBool(sub, 9, m.PunchHoleResponse.IsUDP)
		b = AppendMessage(b, 11, sub)
	} else if m.RegisterPk != nil {
		var sub []byte
		sub = AppendString(sub, 1, m.RegisterPk.ID)
		sub = AppendBytes(sub, 2, m.RegisterPk.UUID)
		sub = AppendBytes(sub, 3, m.RegisterPk.PK)
		sub = AppendString(sub, 4, m.RegisterPk.OldID)
		sub = AppendBool(sub, 5, m.RegisterPk.NoRegisterDevice)
		b = AppendMessage(b, 15, sub)
	} else if m.RegisterPkResponse != nil {
		var sub []byte
		sub = AppendInt32(sub, 1, int32(m.RegisterPkResponse.Result))
		sub = AppendInt32(sub, 2, m.RegisterPkResponse.KeepAlive)
		b = AppendMessage(b, 16, sub)
	} else if m.RequestRelay != nil {
		var sub []byte
		sub = AppendString(sub, 1, m.RequestRelay.ID)
		sub = AppendString(sub, 2, m.RequestRelay.UUID)
		sub = AppendBytes(sub, 3, m.RequestRelay.SocketAddr)
		sub = AppendString(sub, 4, m.RequestRelay.RelayServer)
		sub = AppendBool(sub, 5, m.RequestRelay.Secure)
		sub = AppendString(sub, 6, m.RequestRelay.LicenceKey)
		sub = AppendInt32(sub, 7, int32(m.RequestRelay.ConnType))
		sub = AppendString(sub, 8, m.RequestRelay.Token)
		b = AppendMessage(b, 18, sub)
	} else if m.RelayResponse != nil {
		var sub []byte
		sub = AppendBytes(sub, 1, m.RelayResponse.SocketAddr)
		sub = AppendString(sub, 2, m.RelayResponse.UUID)
		sub = AppendString(sub, 3, m.RelayResponse.RelayServer)
		if m.RelayResponse.ID != "" {
			sub = AppendString(sub, 4, m.RelayResponse.ID)
		} else if len(m.RelayResponse.PK) > 0 {
			sub = AppendBytes(sub, 5, m.RelayResponse.PK)
		}
		sub = AppendString(sub, 6, m.RelayResponse.RefuseReason)
		sub = AppendString(sub, 7, m.RelayResponse.Version)
		b = AppendMessage(b, 19, sub)
	} else if m.TestNatRequest != nil {
		b = AppendMessage(b, 20, AppendInt32(nil, 1, m.TestNatRequest.Port))
	} else if m.TestNatResponse != nil {
		b = AppendMessage(b, 21, AppendInt32(nil, 1, m.TestNatResponse.Port))
	} else if m.KeyExchange != nil {
		var sub []byte
		for _, k := range m.KeyExchange.Keys {
			sub = AppendBytes(sub, 1, k)
		}
		sub = AppendUint32(sub, 2, m.KeyExchange.Version)
		b = AppendMessage(b, 25, sub)
	}
	return b
}

func UnmarshalRendezvousMessage(data []byte) (*RendezvousMessage, error) {
	msg := &RendezvousMessage{}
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
		case 6:
			rp := &RegisterPeer{}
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
					rp.ID = s
					raw = raw[k:]
				} else if f2 == 2 && w2 == WireVarint {
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rp.Serial = int32(v)
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.RegisterPeer = rp
		case 7:
			rpr := &RegisterPeerResponse{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				if f2 == 2 && w2 == WireVarint {
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rpr.RequestPK = v != 0
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.RegisterPeerResponse = rpr
		case 8:
			phr := &PunchHoleRequest{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					phr.ID = s
					raw = raw[k:]
				case f2 == 2 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					phr.NatType = NatType(v)
					raw = raw[k:]
				case f2 == 3 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					phr.LicenceKey = s
					raw = raw[k:]
				case f2 == 4 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					phr.ConnType = ConnType(v)
					raw = raw[k:]
				case f2 == 5 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					phr.Token = s
					raw = raw[k:]
				case f2 == 6 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					phr.Version = s
					raw = raw[k:]
				case f2 == 7 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					phr.UDPPort = int32(v)
					raw = raw[k:]
				case f2 == 8 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					phr.ForceRelay = v != 0
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.PunchHoleRequest = phr
		case 9:
			ph := &PunchHole{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireBytes:
					v, k, err := ConsumeBytes(raw)
					if err != nil {
						return nil, err
					}
					ph.SocketAddr = v
					raw = raw[k:]
				case f2 == 2 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					ph.RelayServer = s
					raw = raw[k:]
				case f2 == 3 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					ph.NatType = NatType(v)
					raw = raw[k:]
				case f2 == 4 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					ph.UDPPort = int32(v)
					raw = raw[k:]
				case f2 == 5 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					ph.ForceRelay = v != 0
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.PunchHole = ph
		case 10:
			phs := &PunchHoleSent{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireBytes:
					v, k, err := ConsumeBytes(raw)
					if err != nil {
						return nil, err
					}
					phs.SocketAddr = v
					raw = raw[k:]
				case f2 == 2 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					phs.ID = s
					raw = raw[k:]
				case f2 == 3 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					phs.RelayServer = s
					raw = raw[k:]
				case f2 == 4 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					phs.NatType = NatType(v)
					raw = raw[k:]
				case f2 == 5 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					phs.Version = s
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.PunchHoleSent = phs
		case 11:
			phr := &PunchHoleResponse{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireBytes:
					v, k, err := ConsumeBytes(raw)
					if err != nil {
						return nil, err
					}
					phr.SocketAddr = v
					raw = raw[k:]
				case f2 == 2 && w2 == WireBytes:
					v, k, err := ConsumeBytes(raw)
					if err != nil {
						return nil, err
					}
					phr.PK = v
					raw = raw[k:]
				case f2 == 3 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					phr.Failure = PunchHoleFailure(v)
					phr.HasFailure = true
					raw = raw[k:]
				case f2 == 4 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					phr.RelayServer = s
					raw = raw[k:]
				case f2 == 5 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					phr.NatType = NatType(v)
					raw = raw[k:]
				case f2 == 6 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					phr.IsLocal = v != 0
					raw = raw[k:]
				case f2 == 7 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					phr.OtherFailure = s
					raw = raw[k:]
				case f2 == 9 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					phr.IsUDP = v != 0
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.PunchHoleResponse = phr
		case 12:
			fla := &FetchLocalAddr{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				if f2 == 1 && w2 == WireBytes {
					v, k, err := ConsumeBytes(raw)
					if err != nil {
						return nil, err
					}
					fla.SocketAddr = v
					raw = raw[k:]
				} else if f2 == 2 && w2 == WireBytes {
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					fla.RelayServer = s
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.FetchLocalAddr = fla
		case 14:
			cu := &ConfigUpdate{}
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
					cu.Serial = int32(v)
					raw = raw[k:]
				} else if f2 == 2 && w2 == WireBytes {
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					cu.RendezvousServers = append(cu.RendezvousServers, s)
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.ConfigUpdate = cu
		case 15:
			rpk := &RegisterPk{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rpk.ID = s
					raw = raw[k:]
				case f2 == 2 && w2 == WireBytes:
					v, k, err := ConsumeBytes(raw)
					if err != nil {
						return nil, err
					}
					rpk.UUID = v
					raw = raw[k:]
				case f2 == 3 && w2 == WireBytes:
					v, k, err := ConsumeBytes(raw)
					if err != nil {
						return nil, err
					}
					rpk.PK = v
					raw = raw[k:]
				case f2 == 4 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rpk.OldID = s
					raw = raw[k:]
				case f2 == 5 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rpk.NoRegisterDevice = v != 0
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.RegisterPk = rpk
		case 16:
			rpkr := &RegisterPkResponse{}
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
					rpkr.Result = RegisterPkResult(v)
					raw = raw[k:]
				} else if f2 == 2 && w2 == WireVarint {
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rpkr.KeepAlive = int32(v)
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.RegisterPkResponse = rpkr
		case 18:
			rr := &RequestRelay{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rr.ID = s
					raw = raw[k:]
				case f2 == 2 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rr.UUID = s
					raw = raw[k:]
				case f2 == 3 && w2 == WireBytes:
					v, k, err := ConsumeBytes(raw)
					if err != nil {
						return nil, err
					}
					rr.SocketAddr = v
					raw = raw[k:]
				case f2 == 4 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rr.RelayServer = s
					raw = raw[k:]
				case f2 == 5 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rr.Secure = v != 0
					raw = raw[k:]
				case f2 == 6 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rr.LicenceKey = s
					raw = raw[k:]
				case f2 == 7 && w2 == WireVarint:
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					rr.ConnType = ConnType(v)
					raw = raw[k:]
				case f2 == 8 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rr.Token = s
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.RequestRelay = rr
		case 19:
			rr := &RelayResponse{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				switch {
				case f2 == 1 && w2 == WireBytes:
					v, k, err := ConsumeBytes(raw)
					if err != nil {
						return nil, err
					}
					rr.SocketAddr = v
					raw = raw[k:]
				case f2 == 2 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rr.UUID = s
					raw = raw[k:]
				case f2 == 3 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rr.RelayServer = s
					raw = raw[k:]
				case f2 == 4 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rr.ID = s
					raw = raw[k:]
				case f2 == 5 && w2 == WireBytes:
					v, k, err := ConsumeBytes(raw)
					if err != nil {
						return nil, err
					}
					rr.PK = v
					raw = raw[k:]
				case f2 == 6 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rr.RefuseReason = s
					raw = raw[k:]
				case f2 == 7 && w2 == WireBytes:
					s, k, err := ConsumeString(raw)
					if err != nil {
						return nil, err
					}
					rr.Version = s
					raw = raw[k:]
				default:
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.RelayResponse = rr
		case 25:
			ke := &KeyExchange{}
			for len(raw) > 0 {
				f2, w2, n2, err := ConsumeTag(raw)
				if err != nil {
					return nil, err
				}
				raw = raw[n2:]
				if f2 == 1 && w2 == WireBytes {
					v, k, err := ConsumeBytes(raw)
					if err != nil {
						return nil, err
					}
					ke.Keys = append(ke.Keys, v)
					raw = raw[k:]
				} else if f2 == 2 && w2 == WireVarint {
					v, k, err := ConsumeVarint(raw)
					if err != nil {
						return nil, err
					}
					ke.Version = uint32(v)
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.KeyExchange = ke
		case 20:
			tn := &TestNatRequest{}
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
					tn.Port = int32(v)
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.TestNatRequest = tn
		case 21:
			tn := &TestNatResponse{}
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
					tn.Port = int32(v)
					raw = raw[k:]
				} else {
					k, err := SkipField(raw, w2)
					if err != nil {
						return nil, err
					}
					raw = raw[k:]
				}
			}
			msg.TestNatResponse = tn
		}
	}
	return msg, nil
}
