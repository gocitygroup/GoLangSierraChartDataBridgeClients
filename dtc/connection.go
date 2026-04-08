package dtc

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"
)

// ConnectionState represents the lifecycle state of the DTC connection.
type ConnectionState int

const (
	StateDisconnected ConnectionState = iota
	StateConnecting
	StateEncoding
	StateLoggingIn
	StateConnected
	StateReconnecting
)

func (s ConnectionState) String() string {
	switch s {
	case StateDisconnected:
		return "DISCONNECTED"
	case StateConnecting:
		return "CONNECTING"
	case StateEncoding:
		return "ENCODING"
	case StateLoggingIn:
		return "LOGGING_IN"
	case StateConnected:
		return "CONNECTED"
	case StateReconnecting:
		return "RECONNECTING"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", s)
	}
}

// Config holds the connection configuration.
type Config struct {
	Host                string
	Port                int
	Username            string
	Password            string
	HeartbeatInterval   int32 // seconds (5-60)
	ReconnectEnabled    bool
	ReconnectInitialMs  int   // initial backoff in milliseconds
	ReconnectMaxMs      int   // max backoff in milliseconds
	ReconnectMaxRetries int   // 0 = unlimited
	LogonInteger1Flags  int32 // capability flags for LOGON_REQUEST
}

// DefaultConfig returns a sensible default configuration.
func DefaultConfig() Config {
	return Config{
		Host:                "127.0.0.1",
		Port:                DefaultDataPort,
		HeartbeatInterval:   20,
		ReconnectEnabled:    true,
		ReconnectInitialMs:  1000,
		ReconnectMaxMs:      30000,
		ReconnectMaxRetries: 0, // unlimited
		LogonInteger1Flags: LogonFlagSupportUnbundledTrades |
			LogonFlagUseMarketDepthUpdateFloatMs |
			LogonFlagSupportMarketDepthSnapshotLevelFloat |
			LogonFlagSupportTradeUnbundled2 |
			LogonFlagSupportBidAskMicrosecond,
	}
}

// Connection manages a TCP connection to the Sierra Chart DTC server.
type Connection struct {
	config Config
	conn   net.Conn
	reader *bufio.Reader
	mu     sync.Mutex
	state  ConnectionState

	// Callbacks
	OnStateChange func(old, new ConnectionState)
	OnError       func(error)

	// Internal
	heartbeatCancel func()
	stopCh         chan struct{}
	wg             sync.WaitGroup
}

// NewConnection creates a new DTC connection manager.
func NewConnection(config Config) *Connection {
	return &Connection{
		config: config,
		state:  StateDisconnected,
		stopCh: make(chan struct{}),
	}
}

// Connect establishes a TCP connection and performs the DTC handshake
// (encoding request + logon).
func (c *Connection) Connect() error {
	c.mu.Lock()
	if c.state == StateConnected || c.state == StateConnecting ||
		c.state == StateEncoding || c.state == StateLoggingIn {
		c.mu.Unlock()
		return fmt.Errorf("already in state %s", c.state)
	}
	c.mu.Unlock()

	return c.dial()
}

func (c *Connection) dial() error {
	addr := fmt.Sprintf("%s:%d", c.config.Host, c.config.Port)
	slog.Info("connecting to DTC server", "address", addr)
	c.setState(StateConnecting)

	conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		c.setState(StateDisconnected)
		return fmt.Errorf("tcp dial failed: %w", err)
	}

	c.mu.Lock()
	c.conn = conn
	c.reader = bufio.NewReaderSize(conn, 65536)
	c.mu.Unlock()

	// Step 1: Send ENCODING_REQUEST
	c.setState(StateEncoding)
	if err := c.send(BuildEncodingRequest()); err != nil {
		c.closeConn()
		c.setState(StateDisconnected)
		return fmt.Errorf("send encoding request: %w", err)
	}

	// Read ENCODING_RESPONSE
	resp, err := c.readMessage()
	if err != nil {
		c.closeConn()
		c.setState(StateDisconnected)
		return fmt.Errorf("read encoding response: %w", err)
	}
	if resp.Type != MsgEncodingResp {
		c.closeConn()
		c.setState(StateDisconnected)
		return fmt.Errorf("expected ENCODING_RESPONSE (7), got type %d", resp.Type)
	}
	slog.Info("encoding negotiated", "encoding", "BINARY")

	// Step 2: Send LOGON_REQUEST
	c.setState(StateLoggingIn)
	logon := BuildLogonRequest(
		c.config.Username,
		c.config.Password,
		c.config.HeartbeatInterval,
		c.config.LogonInteger1Flags,
	)
	if err := c.send(logon); err != nil {
		c.closeConn()
		c.setState(StateDisconnected)
		return fmt.Errorf("send logon request: %w", err)
	}

	// Read LOGON_RESPONSE
	resp, err = c.readMessage()
	if err != nil {
		c.closeConn()
		c.setState(StateDisconnected)
		return fmt.Errorf("read logon response: %w", err)
	}
	if resp.Type != MsgLogonResponse {
		c.closeConn()
		c.setState(StateDisconnected)
		return fmt.Errorf("expected LOGON_RESPONSE (2), got type %d", resp.Type)
	}

	lr, err := DecodeLogonResponse(resp.Raw)
	if err != nil {
		c.closeConn()
		c.setState(StateDisconnected)
		return fmt.Errorf("decode logon response: %w", err)
	}

	if lr.Result != LogonSuccess {
		c.closeConn()
		c.setState(StateDisconnected)
		return fmt.Errorf("logon failed: result=%d text=%q", lr.Result, lr.ResultText)
	}

	slog.Info("logged in to DTC server",
		"server", lr.ServerName,
		"market_data", lr.MarketDataSupported,
		"market_depth", lr.MarketDepthIsSupported,
		"trading", lr.TradingIsSupported,
	)

	c.setState(StateConnected)
	c.startHeartbeatMonitor()
	return nil
}

// Disconnect gracefully closes the connection.
func (c *Connection) Disconnect() error {
	c.mu.Lock()
	if c.conn == nil {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	// Stop heartbeat and message loop
	if c.heartbeatCancel != nil {
		c.heartbeatCancel()
	}
	close(c.stopCh)
	c.wg.Wait()

	// Send LOGOFF
	_ = c.send(BuildLogoff("client shutdown", true))
	c.closeConn()
	c.setState(StateDisconnected)
	slog.Info("disconnected from DTC server")
	return nil
}

// ReadMessage reads the next message from the connection.
// This is the primary read loop method — it handles framing.
func (c *Connection) ReadMessage() (*ParsedMessage, error) {
	return c.readMessage()
}

func (c *Connection) readMessage() (*ParsedMessage, error) {
	c.mu.Lock()
	r := c.reader
	c.mu.Unlock()

	if r == nil {
		return nil, errors.New("not connected")
	}

	// Read the 2-byte size field first
	var sizeBuf [2]byte
	if _, err := io.ReadFull(r, sizeBuf[:]); err != nil {
		return nil, fmt.Errorf("read size: %w", err)
	}
	size := int(uint16(sizeBuf[0]) | uint16(sizeBuf[1])<<8)
	if size < HeaderSize {
		return nil, fmt.Errorf("invalid message size: %d", size)
	}

	// Read the rest of the message (size - 2 bytes for type + payload)
	rest := make([]byte, size-2)
	if _, err := io.ReadFull(r, rest); err != nil {
		return nil, fmt.Errorf("read payload: %w", err)
	}

	// Assemble full message: size + rest
	full := make([]byte, size)
	copy(full[0:2], sizeBuf[:])
	copy(full[2:], rest)

	return DecodeMessage(full)
}

// Send writes a message to the connection.
func (c *Connection) Send(msg []byte) error {
	return c.send(msg)
}

func (c *Connection) send(msg []byte) error {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()

	if conn == nil {
		return errors.New("not connected")
	}
	_, err := conn.Write(msg)
	return err
}

// State returns the current connection state.
func (c *Connection) State() ConnectionState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

func (c *Connection) setState(s ConnectionState) {
	c.mu.Lock()
	old := c.state
	c.state = s
	c.mu.Unlock()

	if old != s {
		slog.Info("connection state changed", "from", old, "to", s)
		if c.OnStateChange != nil {
			c.OnStateChange(old, s)
		}
	}
}

func (c *Connection) closeConn() {
	c.mu.Lock()
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
		c.reader = nil
	}
	c.mu.Unlock()
}

// startHeartbeatMonitor starts a goroutine that sends heartbeats and
// detects dead connections.
func (c *Connection) startHeartbeatMonitor() {
	done := make(chan struct{})
	c.mu.Lock()
	c.heartbeatCancel = func() { close(done) }
	c.mu.Unlock()

	interval := time.Duration(c.config.HeartbeatInterval) * time.Second
	deadline := interval * 2 // consider dead after 2x interval

	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		lastRead := time.Now()

		for {
			select {
			case <-done:
				return
			case <-c.stopCh:
				return
			case <-ticker.C:
				// Send heartbeat
				if err := c.send(BuildHeartbeat()); err != nil {
					slog.Error("heartbeat send failed", "error", err)
					if c.config.ReconnectEnabled {
						go c.handleReconnect()
						return
					}
					return
				}
				// Check for dead connection (no reads)
				if time.Since(lastRead) > deadline {
					slog.Warn("no data received within deadline, connection may be dead",
						"deadline", deadline)
					if c.config.ReconnectEnabled {
						go c.handleReconnect()
						return
					}
				}
			}
		}
	}()
}

// UpdateLastRead should be called when a message is successfully read
// to keep the heartbeat monitor informed.
func (c *Connection) UpdateLastRead() {
	// The heartbeat goroutine reads lastRead, but for now we keep it simple.
	// A more sophisticated approach would use atomic or a channel.
}

// handleReconnect manages the reconnection process with exponential backoff.
func (c *Connection) handleReconnect() {
	c.setState(StateReconnecting)
	c.closeConn()

	backoff := time.Duration(c.config.ReconnectInitialMs) * time.Millisecond
	maxBackoff := time.Duration(c.config.ReconnectMaxMs) * time.Millisecond
	attempt := 0

	for {
		select {
		case <-c.stopCh:
			return
		default:
		}

		if c.config.ReconnectMaxRetries > 0 && attempt >= c.config.ReconnectMaxRetries {
			slog.Error("max reconnect retries reached", "attempts", attempt)
			c.setState(StateDisconnected)
			return
		}

		attempt++
		slog.Info("reconnect attempt", "attempt", attempt, "backoff_ms", backoff.Milliseconds())

		time.Sleep(backoff)

		if err := c.dial(); err != nil {
			slog.Warn("reconnect failed", "attempt", attempt, "error", err)
			backoff = backoff * 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
			continue
		}

		slog.Info("reconnected successfully")
		return
	}
}

// IsConnected returns true if the connection is in the CONNECTED state.
func (c *Connection) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state == StateConnected
}