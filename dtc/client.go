package dtc

import (
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
)

// Subscription represents an active market data or depth subscription.
type Subscription struct {
	SymbolID uint32
	Symbol   string
	Exchange string
	Depth    bool // true = market depth, false = market data (time & sales)
}

// TradeHandler is called when a trade/tick message is received.
type TradeHandler func(trade *TradeData)

// DepthHandler is called when a market depth update is received.
type DepthHandler func(depth *DepthData)

// Client is the high-level DTC client that orchestrates connection,
// subscriptions, and message dispatch.
type Client struct {
	conn *Connection
	cfg  Config

	mu            sync.Mutex
	subscriptions map[uint32]*Subscription
	nextSymbolID  atomic.Uint32

	tradeHandler TradeHandler
	depthHandler DepthHandler

	stopCh chan struct{}
	wg     sync.WaitGroup
}

// TradeData represents a single trade/tick from Time & Sales.
type TradeData struct {
	SymbolID   uint32
	Symbol     string
	Price      float64
	Volume     float64
	DateTime   float64
	AtBidOrAsk uint16
}

// DepthData represents a single market depth level update.
type DepthData struct {
	SymbolID          uint32
	Symbol            string
	Side             uint8  // 1=BID, 2=ASK
	Price            float64
	Quantity         float64
	UpdateType       uint8  // 1=INSERT/UPDATE, 2=DELETE
	NumOrders       uint32
	Level           uint16
	FinalUpdateInBatch uint8
	DateTime        float64
}

// NewClient creates a new DTC client.
func NewClient(cfg Config) *Client {
	c := &Client{
		conn:          NewConnection(cfg),
		cfg:           cfg,
		subscriptions: make(map[uint32]*Subscription),
		stopCh:       make(chan struct{}),
	}
	c.nextSymbolID.Store(1)
	return c
}

// SetTradeHandler sets the callback for trade/tick data.
func (c *Client) SetTradeHandler(h TradeHandler) {
	c.tradeHandler = h
}

// SetDepthHandler sets the callback for market depth updates.
func (c *Client) SetDepthHandler(h DepthHandler) {
	c.depthHandler = h
}

// Connect connects to the DTC server and performs the handshake.
func (c *Client) Connect() error {
	return c.conn.Connect()
}

// Disconnect gracefully disconnects from the DTC server.
func (c *Client) Disconnect() error {
	close(c.stopCh)
	c.wg.Wait()
	return c.conn.Disconnect()
}

// SubscribeMarketData subscribes to Time & Sales for the given symbol.
// Returns the assigned SymbolID for correlation.
func (c *Client) SubscribeMarketData(symbol, exchange string) (uint32, error) {
	if !c.conn.IsConnected() {
		return 0, fmt.Errorf("not connected")
	}

	symbolID := c.nextSymbolID.Add(1) - 1
	sub := &Subscription{
		SymbolID: symbolID,
		Symbol:   symbol,
		Exchange: exchange,
		Depth:    false,
	}

	c.mu.Lock()
	c.subscriptions[symbolID] = sub
	c.mu.Unlock()

	msg := BuildMarketDataRequest(RequestActionSubscribe, symbolID, symbol, exchange)
	if err := c.conn.Send(msg); err != nil {
		return 0, fmt.Errorf("send market data request: %w", err)
	}

	slog.Info("subscribed to market data", "symbol", symbol, "exchange", exchange, "symbolID", symbolID)
	return symbolID, nil
}

// UnsubscribeMarketData unsubscribes from Time & Sales for the given symbol.
func (c *Client) UnsubscribeMarketData(symbolID uint32) error {
	if !c.conn.IsConnected() {
		return fmt.Errorf("not connected")
	}

	c.mu.Lock()
	sub, ok := c.subscriptions[symbolID]
	if !ok {
		c.mu.Unlock()
		return fmt.Errorf("no subscription for symbolID %d", symbolID)
	}
	delete(c.subscriptions, symbolID)
	c.mu.Unlock()

	msg := BuildMarketDataRequest(RequestActionUnsubscribe, symbolID, sub.Symbol, sub.Exchange)
	if err := c.conn.Send(msg); err != nil {
		return fmt.Errorf("send market data unsubscribe: %w", err)
	}

	slog.Info("unsubscribed from market data", "symbol", sub.Symbol, "symbolID", symbolID)
	return nil
}

// SubscribeMarketDepth subscribes to market depth for the given symbol.
// Returns the assigned SymbolID for correlation.
func (c *Client) SubscribeMarketDepth(symbol, exchange string, numLevels int32) (uint32, error) {
	if !c.conn.IsConnected() {
		return 0, fmt.Errorf("not connected")
	}

	symbolID := c.nextSymbolID.Add(1) - 1
	sub := &Subscription{
		SymbolID: symbolID,
		Symbol:   symbol,
		Exchange: exchange,
		Depth:    true,
	}

	c.mu.Lock()
	c.subscriptions[symbolID] = sub
	c.mu.Unlock()

	msg := BuildMarketDepthRequest(RequestActionSubscribe, symbolID, symbol, exchange, numLevels)
	if err := c.conn.Send(msg); err != nil {
		return 0, fmt.Errorf("send market depth request: %w", err)
	}

	slog.Info("subscribed to market depth", "symbol", symbol, "exchange", exchange, "symbolID", symbolID, "numLevels", numLevels)
	return symbolID, nil
}

// UnsubscribeMarketDepth unsubscribes from market depth.
func (c *Client) UnsubscribeMarketDepth(symbolID uint32) error {
	if !c.conn.IsConnected() {
		return fmt.Errorf("not connected")
	}

	c.mu.Lock()
	sub, ok := c.subscriptions[symbolID]
	if !ok {
		c.mu.Unlock()
		return fmt.Errorf("no subscription for symbolID %d", symbolID)
	}
	delete(c.subscriptions, symbolID)
	c.mu.Unlock()

	msg := BuildMarketDepthRequest(RequestActionUnsubscribe, symbolID, sub.Symbol, sub.Exchange, 0)
	if err := c.conn.Send(msg); err != nil {
		return fmt.Errorf("send market depth unsubscribe: %w", err)
	}

	slog.Info("unsubscribed from market depth", "symbol", sub.Symbol, "symbolID", symbolID)
	return nil
}

// RunMessageLoop starts the main message read loop. This blocks until
// the connection is lost or Stop is called.
func (c *Client) RunMessageLoop() {
	for {
		select {
		case <-c.stopCh:
			return
		default:
		}

		msg, err := c.conn.ReadMessage()
		if err != nil {
			slog.Error("read message error", "error", err)
			if c.conn.State() == StateDisconnected || c.conn.State() == StateReconnecting {
				// Wait for reconnection or stop
				continue
			}
			return
		}

		c.dispatchMessage(msg)
	}
}

// dispatchMessage routes a parsed message to the appropriate handler.
func (c *Client) dispatchMessage(msg *ParsedMessage) {
	switch msg.Type {
	case MsgHeartbeat:
		// Heartbeats are handled internally; just log at debug level
		slog.Debug("heartbeat received")

	case MsgLogonResponse:
		slog.Debug("logon response received (already handled during connect)")

	case MsgMarketDataUpdateTrade: // 107
		c.handleTrade(msg)

	case MsgMarketDataUpdateTradeUnbundled2: // 146
		c.handleTradeUnbundled2(msg)

	case MsgMarketDataUpdateBidAsk: // 108
		c.handleBidAsk(msg)

	case MsgMarketDepthUpdateLevel: // 106
		c.handleDepthUpdate(msg)

	case MsgMarketDepthUpdateLevelFloatMs: // 140
		c.handleDepthUpdateFloatMs(msg)

	case MsgMarketDepthSnapshotLevel: // 122
		c.handleDepthSnapshot(msg)

	case MsgMarketDepthSnapshotLevelFloat: // 145
		c.handleDepthSnapshotFloat(msg)

	case MsgMarketDataFeedStatus: // 100
		slog.Info("market data feed status", "raw_size", len(msg.Raw))

	case MsgMarketDataFeedSymbolStatus: // 116
		slog.Info("market data feed symbol status", "raw_size", len(msg.Raw))

	case MsgMarketDataSnapshot: // 104
		slog.Debug("market data snapshot received", "raw_size", len(msg.Raw))

	default:
		slog.Debug("unhandled message type", "type", msg.Type, "size", len(msg.Raw))
	}
}

func (c *Client) handleTrade(msg *ParsedMessage) {
	t, err := DecodeMarketDataUpdateTrade(msg.Raw)
	if err != nil {
		slog.Error("decode trade", "error", err)
		return
	}

	sym := c.lookupSymbol(t.SymbolID)
	td := &TradeData{
		SymbolID:   t.SymbolID,
		Symbol:     sym,
		Price:      t.Price,
		Volume:     t.Volume,
		DateTime:   t.DateTime,
		AtBidOrAsk: t.AtBidOrAsk,
	}

	if c.tradeHandler != nil {
		c.tradeHandler(td)
	}
}

func (c *Client) handleTradeUnbundled2(msg *ParsedMessage) {
	t, err := DecodeMarketDataUpdateTradeUnbundled2(msg.Raw)
	if err != nil {
		slog.Error("decode trade unbundled2", "error", err)
		return
	}

	sym := c.lookupSymbol(t.SymbolID)
	td := &TradeData{
		SymbolID:   t.SymbolID,
		Symbol:     sym,
		Price:      float64(t.Price),
		Volume:     float64(t.Volume),
		DateTime:   float64(t.DateTime) / 1e6, // microseconds -> seconds
		AtBidOrAsk: uint16(t.AtBidOrAsk),
	}

	if c.tradeHandler != nil {
		c.tradeHandler(td)
	}
}

func (c *Client) handleBidAsk(msg *ParsedMessage) {
	ba, err := DecodeMarketDataUpdateBidAsk(msg.Raw)
	if err != nil {
		slog.Error("decode bid/ask", "error", err)
		return
	}
	slog.Debug("bid/ask update",
		"symbolID", ba.SymbolID,
		"bid", ba.BidPrice,
		"ask", ba.AskPrice,
		"bidVol", ba.BidVolume,
		"askVol", ba.AskVolume,
	)
}

func (c *Client) handleDepthUpdate(msg *ParsedMessage) {
	d, err := DecodeMarketDepthUpdateLevel(msg.Raw)
	if err != nil {
		slog.Error("decode depth update", "error", err)
		return
	}

	sym := c.lookupSymbol(d.SymbolID)
	dd := &DepthData{
		SymbolID:          d.SymbolID,
		Symbol:           sym,
		Side:             uint8(d.Side),
		Price:            d.Price,
		Quantity:         d.Quantity,
		UpdateType:       d.UpdateType,
		NumOrders:        d.NumOrders,
		Level:            d.Level,
		FinalUpdateInBatch: d.FinalUpdateInBatch,
		DateTime:         d.DateTime,
	}

	if c.depthHandler != nil {
		c.depthHandler(dd)
	}
}

func (c *Client) handleDepthUpdateFloatMs(msg *ParsedMessage) {
	d, err := DecodeMarketDepthUpdateLevelFloatMs(msg.Raw)
	if err != nil {
		slog.Error("decode depth update float/ms", "error", err)
		return
	}

	sym := c.lookupSymbol(d.SymbolID)
	dd := &DepthData{
		SymbolID:          d.SymbolID,
		Symbol:           sym,
		Side:             d.Side,
		Price:            float64(d.Price),
		Quantity:         float64(d.Quantity),
		UpdateType:       d.UpdateType,
		NumOrders:        uint32(d.NumOrders),
		Level:            d.Level,
		FinalUpdateInBatch: d.FinalUpdateInBatch,
		DateTime:         float64(d.DateTime) / 1e6, // microseconds -> seconds
	}

	if c.depthHandler != nil {
		c.depthHandler(dd)
	}
}

func (c *Client) handleDepthSnapshot(msg *ParsedMessage) {
	d, err := DecodeMarketDepthSnapshotLevel(msg.Raw)
	if err != nil {
		slog.Error("decode depth snapshot", "error", err)
		return
	}

	sym := c.lookupSymbol(d.SymbolID)
	dd := &DepthData{
		SymbolID:     d.SymbolID,
		Symbol:       sym,
		Side:         uint8(d.Side),
		Price:        d.Price,
		Quantity:     d.Quantity,
		Level:        d.Level,
		NumOrders:    d.NumOrders,
		DateTime:     d.DateTime,
	}

	if c.depthHandler != nil {
		c.depthHandler(dd)
	}
}

func (c *Client) handleDepthSnapshotFloat(msg *ParsedMessage) {
	d, err := DecodeMarketDepthSnapshotLevelFloat(msg.Raw)
	if err != nil {
		slog.Error("decode depth snapshot float", "error", err)
		return
	}

	sym := c.lookupSymbol(d.SymbolID)
	dd := &DepthData{
		SymbolID:   d.SymbolID,
		Symbol:     sym,
		Side:       d.Side,
		Price:      float64(d.Price),
		Quantity:   float64(d.Quantity),
		NumOrders:  d.NumOrders,
		Level:      d.Level,
	}

	if c.depthHandler != nil {
		c.depthHandler(dd)
	}
}

func (c *Client) lookupSymbol(symbolID uint32) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if sub, ok := c.subscriptions[symbolID]; ok {
		return sub.Symbol
	}
	return fmt.Sprintf("SID_%d", symbolID)
}