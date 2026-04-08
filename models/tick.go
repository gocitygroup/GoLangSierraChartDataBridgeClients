// Package models defines the domain data types for the data bridge.
// These are the clean, consumer-friendly types that downstream systems
// (processing engine, SQLite, WebSocket) will work with.
package models

import (
	"fmt"
	"time"
)

// Tick represents a single trade event from Time & Sales.
type Tick struct {
	// Symbol is the contract/instrument identifier (e.g. "ESM25").
	Symbol string

	// Price is the trade price.
	Price float64

	// Volume is the trade size (number of contracts).
	Volume float64

	// Timestamp is the trade time as a Go time.Time.
	Timestamp time.Time

	// AtBidOrAsk indicates if the trade occurred at bid (1) or ask (2).
	AtBidOrAsk uint16

	// SymbolID is the DTC protocol-assigned symbol identifier.
	SymbolID uint32
}

// AtBid returns true if the trade occurred at the bid price.
func (t *Tick) AtBid() bool { return t.AtBidOrAsk == 1 }

// AtAsk returns true if the trade occurred at the ask price.
func (t *Tick) AtAsk() bool { return t.AtBidOrAsk == 2 }

// String returns a human-readable summary of the tick.
func (t *Tick) String() string {
	side := "  -"
	switch t.AtBidOrAsk {
	case 1:
		side = "BID"
	case 2:
		side = "ASK"
	}
	return fmt.Sprintf("%s %s  price=%-10.4f  vol=%-8.0f  @ %s",
		side, t.Symbol, t.Price, t.Volume, t.Timestamp.Format("15:04:05.000"))
}