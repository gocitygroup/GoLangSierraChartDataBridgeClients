package models

import (
	"fmt"
	"time"
)

// DepthLevel represents a single level in the market depth (order book).
type DepthLevel struct {
	// Symbol is the contract/instrument identifier.
	Symbol string

	// Side is 1 for BID, 2 for ASK.
	Side uint8

	// Price is the price at this level.
	Price float64

	// Quantity is the total size at this level.
	Quantity float64

	// NumOrders is the number of standing orders at this level.
	NumOrders uint32

	// Level is the depth position (0 = best bid/ask).
	Level uint16

	// UpdateType: 1=INSERT/UPDATE, 2=DELETE.
	UpdateType uint8

	// FinalUpdateInBatch indicates if this is the last update in a batch.
	FinalUpdateInBatch uint8

	// Timestamp is when this update occurred.
	Timestamp time.Time

	// SymbolID is the DTC protocol-assigned symbol identifier.
	SymbolID uint32
}

// IsBid returns true if this level is on the bid side.
func (d *DepthLevel) IsBid() bool { return d.Side == 1 }

// IsAsk returns true if this level is on the ask side.
func (d *DepthLevel) IsAsk() bool { return d.Side == 2 }

// IsDelete returns true if this level is being removed.
func (d *DepthLevel) IsDelete() bool { return d.UpdateType == 2 }

// IsInsertOrUpdate returns true if this level is being added or modified.
func (d *DepthLevel) IsInsertOrUpdate() bool { return d.UpdateType == 1 }

// SideString returns "BID" or "ASK" or "UNKNOWN".
func (d *DepthLevel) SideString() string {
	switch d.Side {
	case 1:
		return "BID"
	case 2:
		return "ASK"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", d.Side)
	}
}

// UpdateTypeString returns a human-readable update type.
func (d *DepthLevel) UpdateTypeString() string {
	switch d.UpdateType {
	case 1:
		return "UPD"
	case 2:
		return "DEL"
	default:
		return fmt.Sprintf("???(%d)", d.UpdateType)
	}
}

// String returns a human-readable summary of the depth level.
func (d *DepthLevel) String() string {
	return fmt.Sprintf("%s %s  L%-2d  price=%-10.4f  qty=%-8.0f  orders=%-3d  %s  @ %s",
		d.UpdateTypeString(), d.SideString(), d.Level,
		d.Price, d.Quantity, d.NumOrders,
		d.Symbol, d.Timestamp.Format("15:04:05.000"))
}