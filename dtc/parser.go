package dtc

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"time"
)

// ReadHeader reads the 4-byte DTC header (2 bytes size + 2 bytes type).
func ReadHeader(buf []byte) (size uint16, msgType uint16, err error) {
	if len(buf) < HeaderSize {
		return 0, 0, fmt.Errorf("header too short: %d bytes", len(buf))
	}
	size = binary.LittleEndian.Uint16(buf[0:2])
	msgType = binary.LittleEndian.Uint16(buf[2:4])
	return size, msgType, nil
}

// DecodeMessage decodes a complete DTC message from its raw bytes.
// The buf must include the 4-byte header.
func DecodeMessage(buf []byte) (*ParsedMessage, error) {
	size, msgType, err := ReadHeader(buf)
	if err != nil {
		return nil, err
	}
	if len(buf) < int(size) {
		return nil, fmt.Errorf("message truncated: have %d bytes, need %d", len(buf), size)
	}
	return &ParsedMessage{Type: msgType, Raw: buf[:size]}, nil
}

// --- Pack-1 decoders (no padding, safe for binary.Read) ---

// DecodeMarketDepthUpdateLevelFloatMs decodes Type 140 (Pack 1).
func DecodeMarketDepthUpdateLevelFloatMs(raw []byte) (*MarketDepthUpdateLevelFloatMs, error) {
	if len(raw) < 31 {
		return nil, fmt.Errorf("type 140: need 31 bytes, have %d", len(raw))
	}
	m := &MarketDepthUpdateLevelFloatMs{
		Size:              binary.LittleEndian.Uint16(raw[0:2]),
		Type:              binary.LittleEndian.Uint16(raw[2:4]),
		SymbolID:         binary.LittleEndian.Uint32(raw[4:8]),
		DateTime:         int64(binary.LittleEndian.Uint64(raw[8:16])),
		Price:             math.Float32frombits(binary.LittleEndian.Uint32(raw[16:20])),
		Quantity:          math.Float32frombits(binary.LittleEndian.Uint32(raw[20:24])),
		Side:              raw[24],
		UpdateType:        raw[25],
		NumOrders:         binary.LittleEndian.Uint16(raw[26:28]),
		FinalUpdateInBatch: raw[28],
		Level:             binary.LittleEndian.Uint16(raw[29:31]),
	}
	return m, nil
}

// DecodeMarketDepthSnapshotLevelFloat decodes Type 145 (Pack 1).
func DecodeMarketDepthSnapshotLevelFloat(raw []byte) (*MarketDepthSnapshotLevelFloat, error) {
	if len(raw) < 24 {
		return nil, fmt.Errorf("type 145: need 24 bytes, have %d", len(raw))
	}
	m := &MarketDepthSnapshotLevelFloat{
		Size:              binary.LittleEndian.Uint16(raw[0:2]),
		Type:              binary.LittleEndian.Uint16(raw[2:4]),
		SymbolID:         binary.LittleEndian.Uint32(raw[4:8]),
		Price:             math.Float32frombits(binary.LittleEndian.Uint32(raw[8:12])),
		Quantity:          math.Float32frombits(binary.LittleEndian.Uint32(raw[12:16])),
		NumOrders:         binary.LittleEndian.Uint32(raw[16:20]),
		Level:             binary.LittleEndian.Uint16(raw[20:22]),
		Side:              raw[22],
		FinalUpdateInBatch: raw[23],
	}
	return m, nil
}

// DecodeMarketDataUpdateTradeUnbundled2 decodes Type 146 (Pack 1).
func DecodeMarketDataUpdateTradeUnbundled2(raw []byte) (*MarketDataUpdateTradeUnbundled2, error) {
	if len(raw) < 27 {
		return nil, fmt.Errorf("type 146: need 27 bytes, have %d", len(raw))
	}
	m := &MarketDataUpdateTradeUnbundled2{
		Size:     binary.LittleEndian.Uint16(raw[0:2]),
		Type:     binary.LittleEndian.Uint16(raw[2:4]),
		SymbolID: binary.LittleEndian.Uint32(raw[4:8]),
		Price:    math.Float32frombits(binary.LittleEndian.Uint32(raw[8:12])),
		Volume:   binary.LittleEndian.Uint32(raw[12:16]),
		DateTime: int64(binary.LittleEndian.Uint64(raw[16:24])),
		AtBidOrAsk:              raw[24],
		UnbundledTradeIndicator: int8(raw[25]),
		TradeCondition:          int8(raw[26]),
	}
	return m, nil
}

// --- Pack-8 decoders (explicit offset reads due to padding) ---

// LogonResponseFields holds decoded fields from s_LogonResponse (Type 2).
type LogonResponseFields struct {
	ProtocolVersion                    int32
	Result                             int32
	ResultText                         string
	ReconnectAddress                   string
	ServerName                         string
	MarketDepthUpdatesBestBidAndAsk    bool
	TradingIsSupported                 bool
	MarketDepthIsSupported             bool
	MarketDataSupported                bool
	HistoricalPriceDataSupported       bool
}

// DecodeLogonResponse decodes Type 2 (Pack 8).
func DecodeLogonResponse(raw []byte) (*LogonResponseFields, error) {
	if len(raw) < 256 {
		return nil, fmt.Errorf("type 2: need 256 bytes, have %d", len(raw))
	}
	f := &LogonResponseFields{
		ProtocolVersion: int32(binary.LittleEndian.Uint32(raw[4:8])),
		Result:          int32(binary.LittleEndian.Uint32(raw[8:12])),
		ResultText:      trimNull(raw[12:108]),
		ReconnectAddress: trimNull(raw[108:172]),
		ServerName:      trimNull(raw[176:236]),
		MarketDepthUpdatesBestBidAndAsk: raw[236] != 0,
		TradingIsSupported:              raw[237] != 0,
		HistoricalPriceDataSupported:     raw[245] != 0,
		MarketDepthIsSupported:          raw[247] != 0,
		MarketDataSupported:             raw[252] != 0,
	}
	return f, nil
}

// MarketDepthUpdateLevelFields holds decoded fields from s_MarketDepthUpdateLevel (Type 106).
type MarketDepthUpdateLevelFields struct {
	SymbolID          uint32
	Side              uint16
	Price             float64
	Quantity          float64
	UpdateType        uint8
	DateTime         float64 // t_DateTimeWithMilliseconds
	NumOrders        uint32
	FinalUpdateInBatch uint8
	Level             uint16
}

// DecodeMarketDepthUpdateLevel decodes Type 106 (Pack 8, 56 bytes).
func DecodeMarketDepthUpdateLevel(raw []byte) (*MarketDepthUpdateLevelFields, error) {
	if len(raw) < 56 {
		return nil, fmt.Errorf("type 106: need 56 bytes, have %d", len(raw))
	}
	f := &MarketDepthUpdateLevelFields{
		SymbolID:   binary.LittleEndian.Uint32(raw[4:8]),
		Side:       binary.LittleEndian.Uint16(raw[8:10]),
		Price:      math.Float64frombits(binary.LittleEndian.Uint64(raw[16:24])),
		Quantity:   math.Float64frombits(binary.LittleEndian.Uint64(raw[24:32])),
		UpdateType: raw[32],
		DateTime:   math.Float64frombits(binary.LittleEndian.Uint64(raw[40:48])),
		NumOrders: binary.LittleEndian.Uint32(raw[48:52]),
		FinalUpdateInBatch: raw[52],
		Level:      binary.LittleEndian.Uint16(raw[54:56]),
	}
	return f, nil
}

// MarketDataUpdateTradeFields holds decoded fields from s_MarketDataUpdateTrade (Type 107).
type MarketDataUpdateTradeFields struct {
	SymbolID  uint32
	AtBidOrAsk uint16
	Price      float64
	Volume     float64
	DateTime   float64 // t_DateTimeWithMilliseconds
}

// DecodeMarketDataUpdateTrade decodes Type 107 (Pack 8, 40 bytes).
func DecodeMarketDataUpdateTrade(raw []byte) (*MarketDataUpdateTradeFields, error) {
	if len(raw) < 40 {
		return nil, fmt.Errorf("type 107: need 40 bytes, have %d", len(raw))
	}
	f := &MarketDataUpdateTradeFields{
		SymbolID:  binary.LittleEndian.Uint32(raw[4:8]),
		AtBidOrAsk: binary.LittleEndian.Uint16(raw[8:10]),
		Price:     math.Float64frombits(binary.LittleEndian.Uint64(raw[16:24])),
		Volume:    math.Float64frombits(binary.LittleEndian.Uint64(raw[24:32])),
		DateTime:  math.Float64frombits(binary.LittleEndian.Uint64(raw[32:40])),
	}
	return f, nil
}

// MarketDataUpdateBidAskFields holds decoded fields from s_MarketDataUpdateBidAsk (Type 108).
type MarketDataUpdateBidAskFields struct {
	SymbolID  uint32
	BidPrice  float64
	AskPrice  float64
	BidVolume float64
	AskVolume float64
	DateTime  float64
}

// DecodeMarketDataUpdateBidAsk decodes Type 108 (Pack 8, 56 bytes).
func DecodeMarketDataUpdateBidAsk(raw []byte) (*MarketDataUpdateBidAskFields, error) {
	if len(raw) < 56 {
		return nil, fmt.Errorf("type 108: need 56 bytes, have %d", len(raw))
	}
	f := &MarketDataUpdateBidAskFields{
		SymbolID:  binary.LittleEndian.Uint32(raw[4:8]),
		BidPrice:  math.Float64frombits(binary.LittleEndian.Uint64(raw[16:24])),
		AskPrice:  math.Float64frombits(binary.LittleEndian.Uint64(raw[24:32])),
		BidVolume: math.Float64frombits(binary.LittleEndian.Uint64(raw[32:40])),
		AskVolume: math.Float64frombits(binary.LittleEndian.Uint64(raw[40:48])),
		DateTime:  math.Float64frombits(binary.LittleEndian.Uint64(raw[48:56])),
	}
	return f, nil
}

// MarketDepthSnapshotLevelFields holds decoded fields from s_MarketDepthSnapshotLevel (Type 122).
type MarketDepthSnapshotLevelFields struct {
	SymbolID              uint32
	Side                  uint16
	Price                 float64
	Quantity              float64
	Level                 uint16
	IsFirstMessageInBatch bool
	IsLastMessageInBatch  bool
	DateTime              float64
	NumOrders             uint32
}

// DecodeMarketDepthSnapshotLevel decodes Type 122 (Pack 8, 56 bytes).
func DecodeMarketDepthSnapshotLevel(raw []byte) (*MarketDepthSnapshotLevelFields, error) {
	if len(raw) < 56 {
		return nil, fmt.Errorf("type 122: need 56 bytes, have %d", len(raw))
	}
	f := &MarketDepthSnapshotLevelFields{
		SymbolID:   binary.LittleEndian.Uint32(raw[4:8]),
		Side:       binary.LittleEndian.Uint16(raw[8:10]),
		Price:      math.Float64frombits(binary.LittleEndian.Uint64(raw[16:24])),
		Quantity:   math.Float64frombits(binary.LittleEndian.Uint64(raw[24:32])),
		Level:      binary.LittleEndian.Uint16(raw[32:34]),
		IsFirstMessageInBatch: raw[34] != 0,
		IsLastMessageInBatch:  raw[35] != 0,
		DateTime:   math.Float64frombits(binary.LittleEndian.Uint64(raw[40:48])),
		NumOrders:  binary.LittleEndian.Uint32(raw[48:52]),
	}
	return f, nil
}

// --- Message builders ---

// BuildEncodingRequest builds a binary ENCODING_REQUEST message.
func BuildEncodingRequest() []byte {
	buf := make([]byte, 16)
	binary.LittleEndian.PutUint16(buf[0:2], 16) // Size
	binary.LittleEndian.PutUint16(buf[2:4], MsgEncodingReq)
	binary.LittleEndian.PutUint32(buf[4:8], ProtocolVersion)
	binary.LittleEndian.PutUint32(buf[8:12], EncodingBinary)
	copy(buf[12:16], "DTC\x00")
	return buf
}

// BuildLogonRequest builds a LOGON_REQUEST message.
func BuildLogonRequest(username, password string, heartbeatInterval int32, integer1Flags int32) []byte {
	const totalSize = 288
	buf := make([]byte, totalSize)
	binary.LittleEndian.PutUint16(buf[0:2], totalSize)
	binary.LittleEndian.PutUint16(buf[2:4], MsgLogonRequest)
	binary.LittleEndian.PutUint32(buf[4:8], ProtocolVersion)
	copyFixedString(buf[8:40], username)
	copyFixedString(buf[40:72], password)
	// GeneralTextData at 72:136 left empty
	binary.LittleEndian.PutUint32(buf[136:140], uint32(integer1Flags))
	// Integer_2 at 140:144 left 0
	binary.LittleEndian.PutUint32(buf[144:148], uint32(heartbeatInterval))
	copyFixedString(buf[152:184], "") // TradeAccount
	copyFixedString(buf[248:280], "GoDataBridge")
	binary.LittleEndian.PutUint32(buf[280:284], 50) // MarketDataTransmissionInterval ms
	return buf
}

// BuildMarketDataRequest builds a MARKET_DATA_REQUEST (subscribe/unsubscribe).
func BuildMarketDataRequest(action int32, symbolID uint32, symbol, exchange string) []byte {
	const totalSize = 96
	buf := make([]byte, totalSize)
	binary.LittleEndian.PutUint16(buf[0:2], totalSize)
	binary.LittleEndian.PutUint16(buf[2:4], MsgMarketDataRequest)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(action))
	binary.LittleEndian.PutUint32(buf[8:12], symbolID)
	copyFixedString(buf[12:76], symbol)
	copyFixedString(buf[76:92], exchange)
	return buf
}

// BuildMarketDepthRequest builds a MARKET_DEPTH_REQUEST (subscribe/unsubscribe).
func BuildMarketDepthRequest(action int32, symbolID uint32, symbol, exchange string, numLevels int32) []byte {
	const totalSize = 96
	buf := make([]byte, totalSize)
	binary.LittleEndian.PutUint16(buf[0:2], totalSize)
	binary.LittleEndian.PutUint16(buf[2:4], MsgMarketDepthRequest)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(action))
	binary.LittleEndian.PutUint32(buf[8:12], symbolID)
	copyFixedString(buf[12:76], symbol)
	copyFixedString(buf[76:92], exchange)
	binary.LittleEndian.PutUint32(buf[92:96], uint32(numLevels))
	return buf
}

// BuildHeartbeat builds a HEARTBEAT message.
func BuildHeartbeat() []byte {
	buf := make([]byte, 16)
	binary.LittleEndian.PutUint16(buf[0:2], 16)
	binary.LittleEndian.PutUint16(buf[2:4], MsgHeartbeat)
	binary.LittleEndian.PutUint32(buf[4:8], 0) // NumDroppedMessages
	binary.LittleEndian.PutUint64(buf[8:16], uint64(time.Now().UnixMicro()))
	return buf
}

// BuildLogoff builds a LOGOFF message.
func BuildLogoff(reason string, doNotReconnect bool) []byte {
	const totalSize = 104
	buf := make([]byte, totalSize)
	binary.LittleEndian.PutUint16(buf[0:2], totalSize)
	binary.LittleEndian.PutUint16(buf[2:4], MsgLogoff)
	copyFixedString(buf[4:100], reason)
	if doNotReconnect {
		buf[100] = 1
	}
	return buf
}

// --- Helper functions ---

func trimNull(b []byte) string {
	return strings.TrimRight(string(b), "\x00")
}

func copyFixedString(dst []byte, s string) {
	copy(dst, s)
	// Remaining bytes are already zero from make()
}

// SideToString returns a human-readable string for a market depth side value.
func SideToString(side uint8) string {
	switch side {
	case 1:
		return "BID"
	case 2:
		return "ASK"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", side)
	}
}

// SideToString16 returns a human-readable string for a uint16 market depth side value.
func SideToString16(side uint16) string {
	switch side {
	case 1:
		return "BID"
	case 2:
		return "ASK"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", side)
	}
}

// UpdateTypeToString returns a human-readable string for market depth update type.
func UpdateTypeToString(ut uint8) string {
	switch ut {
	case MarketDepthInsertUpdate:
		return "INSERT/UPDATE"
	case MarketDepthDelete:
		return "DELETE"
	default:
		return fmt.Sprintf("UNSET(%d)", ut)
	}
}

// BidAskToString returns a human-readable string for AtBidOrAsk value.
func BidAskToString(v uint16) string {
	switch v {
	case AtBid:
		return "AT_BID"
	case AtAsk:
		return "AT_ASK"
	default:
		return "UNSET"
	}
}

// DtcTimestampToTime converts a DTC t_DateTimeWithMilliseconds (double, seconds since epoch)
// to a Go time.Time.
func DtcTimestampToTime(dt float64) time.Time {
	if dt == 0 {
		return time.Time{}
	}
	sec := int64(dt)
	nsec := int64((dt - float64(sec)) * 1e9)
	return time.Unix(sec, nsec)
}

// DtcMicrosecondsToTime converts a DTC t_DateTimeWithMicrosecondsInt (microseconds since epoch)
// to a Go time.Time.
func DtcMicrosecondsToTime(us int64) time.Time {
	if us == 0 {
		return time.Time{}
	}
	return time.UnixMicro(us)
}