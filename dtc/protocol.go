// Package dtc implements the Sierra Chart DTC (Data and Trading Client) binary protocol.
// All multi-byte fields are little-endian. Pack-8 structs use explicit offset reads
// because Go's natural alignment differs from C's #pragma pack(push, 8).
package dtc

// Protocol version sent in logon requests.
const ProtocolVersion = 8

// Default TCP ports for Sierra Chart DTC server.
const (
	DefaultDataPort    = 11099 // Real-time market data & trading
	DefaultHistoryPort = 11098 // Historical price data
)

// String length constants used in fixed-length char arrays.
const (
	UsernamePasswordLength = 32
	SymbolLength           = 64
	ExchangeLength         = 16
	ClientServerNameLength = 48
	TradeAccountLength    = 32
	GeneralTextDataLength  = 64
	ReasonLength           = 96
	ResultTextLength       = 96
	ReconnectAddrLength    = 64
	HardwareIDLength       = 64
	SymbolExchangeDelimLen = 4
)

// Message type constants (uint16_t on the wire).
const (
	MsgLogonRequest  uint16 = 1
	MsgLogonResponse uint16 = 2
	MsgHeartbeat     uint16 = 3
	MsgLogoff        uint16 = 5
	MsgEncodingReq   uint16 = 6
	MsgEncodingResp  uint16 = 7

	MsgMarketDataFeedStatus       uint16 = 100
	MsgMarketDataRequest          uint16 = 101
	MsgMarketDepthRequest         uint16 = 102
	MsgMarketDataReject           uint16 = 103
	MsgMarketDataSnapshot         uint16 = 104
	MsgMarketDepthUpdateLevel     uint16 = 106
	MsgMarketDataUpdateTrade      uint16 = 107
	MsgMarketDataUpdateBidAsk     uint16 = 108
	MsgMarketDataUpdateSessionVol  uint16 = 113
	MsgMarketDataUpdateSessionHigh uint16 = 114
	MsgMarketDataUpdateSessionLow  uint16 = 115
	MsgMarketDataFeedSymbolStatus  uint16 = 116
	MsgMarketDataUpdateBidAskCompact uint16 = 117
	MsgMarketDataUpdateSessionSettlement uint16 = 119
	MsgMarketDataUpdateSessionOpen uint16 = 120
	MsgMarketDepthReject          uint16 = 121
	MsgMarketDepthSnapshotLevel   uint16 = 122
	MsgMarketDataUpdateOpenInterest uint16 = 124
	MsgMarketDataUpdateTradeCompact uint16 = 112
	MsgMarketDataUpdateSessionNumTrades uint16 = 135
	MsgMarketDataUpdateTradingSessionDate uint16 = 136
	MsgMarketDataUpdateTradeUnbundled uint16 = 137
	MsgTradingSymbolStatus        uint16 = 138
	MsgMarketDepthUpdateLevelFloatMs uint16 = 140
	MsgMarketDepthUpdateLevelNoTs uint16 = 141
	MsgMarketDataUpdateTradeNoTs  uint16 = 142
	MsgMarketDataUpdateBidAskNoTs uint16 = 143
	MsgMarketDataUpdateBidAskMicros uint16 = 144
	MsgMarketDepthSnapshotLevelFloat uint16 = 145
	MsgMarketDataUpdateTradeUnbundled2 uint16 = 146
	MsgMarketDataUpdateLastTradeSnapshot uint16 = 134
)

// EncodingEnum for s_EncodingRequest.
const (
	EncodingBinary                = 0
	EncodingBinaryVariableStrings = 1
	EncodingJSON                  = 2
	EncodingJSONCompact           = 3
	EncodingProtocolBuffers       = 4
)

// LogonStatusEnum values.
const (
	LogonSuccess           = 1
	LogonError              = 2
	LogonErrorNoReconnect   = 3
	LogonReconnectNewAddr   = 4
)

// RequestActionEnum values.
const (
	RequestActionSubscribe                      = 1
	RequestActionUnsubscribe                    = 2
	RequestActionSnapshot                       = 3
	RequestActionSnapshotWithIntervalUpdates    = 4
)

// MarketDepthUpdateTypeEnum values.
const (
	MarketDepthUnset          uint8 = 0
	MarketDepthInsertUpdate   uint8 = 1
	MarketDepthDelete         uint8 = 2
)

// AtBidOrAskEnum (uint16) and AtBidOrAskEnum8 (uint8).
const (
	BidAskUnset   uint16 = 0
	AtBid         uint16 = 1
	AtAsk         uint16 = 2
	BidAskUnset8  uint8  = 0
	AtBid8        uint8  = 1
	AtAsk8        uint8  = 2
)

// FinalUpdateInBatchEnum values.
const (
	FinalUpdateUnset   uint8 = 0
	FinalUpdateTrue    uint8 = 1
	FinalUpdateFalse   uint8 = 2
	FinalUpdateBegin   uint8 = 3
)

// MarketDataFeedStatusEnum values.
const (
	FeedStatusUnset     int32 = 0
	FeedUnavailable     int32 = 1
	FeedAvailable       int32 = 2
)

// LogonRequest Integer_1 capability flags (OR together).
const (
	LogonFlagSupportUnbundledTrades              int32 = 0x4
	LogonFlagUseMarketDepthUpdateFloatMs         int32 = 0x80
	LogonFlagSupportMarketDepthSnapshotLevelFloat int32 = 0x800
	LogonFlagSupportTradeUnbundled2              int32 = 0x80000
	LogonFlagSupportBidAskMicrosecond            int32 = 0x100000
)

// HeaderSize is the fixed 4-byte message header size.
const HeaderSize = 4

// DTCMessage is the raw envelope for any DTC protocol message.
// Size includes the 4-byte header. Type identifies the message kind.
type DTCMessage struct {
	Size uint16
	Type uint16
	Data []byte // payload after the 4-byte header
}

// ParsedMessage holds a decoded DTC message with its type and structured fields.
type ParsedMessage struct {
	Type uint16
	Raw  []byte
}

// --- Go struct types for Pack-1 messages (safe for binary.Read) ---

// MarketDepthUpdateLevelFloatMs (Type 140) — Pack 1, 31 bytes.
type MarketDepthUpdateLevelFloatMs struct {
	Size              uint16
	Type              uint16
	SymbolID          uint32
	DateTime         int64  // t_DateTimeWithMicrosecondsInt
	Price             float32
	Quantity          float32
	Side              uint8
	UpdateType        uint8
	NumOrders        uint16
	FinalUpdateInBatch uint8
	Level             uint16
}

// MarketDepthSnapshotLevelFloat (Type 145) — Pack 1, 24 bytes.
type MarketDepthSnapshotLevelFloat struct {
	Size              uint16
	Type              uint16
	SymbolID          uint32
	Price             float32
	Quantity          float32
	NumOrders        uint32
	Level             uint16
	Side              uint8
	FinalUpdateInBatch uint8
}

// MarketDataUpdateTradeUnbundled2 (Type 146) — Pack 1, 27 bytes.
type MarketDataUpdateTradeUnbundled2 struct {
	Size                    uint16
	Type                    uint16
	SymbolID                uint32
	Price                   float32
	Volume                  uint32
	DateTime                int64
	AtBidOrAsk              uint8
	UnbundledTradeIndicator int8
	TradeCondition          int8
}

// --- Pack-8 message field accessors (explicit offset reads) ---
// These are defined in parser.go to avoid cluttering this file.