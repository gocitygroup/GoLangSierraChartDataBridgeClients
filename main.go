package main

import (
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/gocitygroup/gsignalx/databridge/dtc"
	"github.com/gocitygroup/gsignalx/databridge/models"
)

func main() {
	// Set up structured logger
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	slog.Info("=== Go Data Bridge — Sierra Chart DTC Client ===")

	// Configure connection
	cfg := dtc.DefaultConfig()

	// Override from environment variables if set
	if host := os.Getenv("DTC_HOST"); host != "" {
		cfg.Host = host
	}
	if port := os.Getenv("DTC_PORT"); port != "" {
		var p int
		if _, err := fmt.Sscanf(port, "%d", &p); err == nil {
			cfg.Port = p
		}
	}
	if user := os.Getenv("DTC_USERNAME"); user != "" {
		cfg.Username = user
	}
	if pass := os.Getenv("DTC_PASSWORD"); pass != "" {
		cfg.Password = pass
	}

	// Symbols to subscribe to — override with DTC_SYMBOLS env var
	symbols := []struct {
		Symbol   string
		Exchange string
	}{
		{"ESM25", "CME"},   // E-mini S&P 500
		{"NQM25", "CME"},   // E-mini NASDAQ
	}

	if symEnv := os.Getenv("DTC_SYMBOLS"); symEnv != "" {
		// Parse as "SYM1:EXCH1,SYM2:EXCH2"
		symbols = parseSymbolsEnv(symEnv)
	}

	// Create client
	client := dtc.NewClient(cfg)

	// Set up trade handler — logs and converts to models.Tick
	client.SetTradeHandler(func(td *dtc.TradeData) {
		tick := models.Tick{
			Symbol:     td.Symbol,
			Price:      td.Price,
			Volume:     td.Volume,
			Timestamp:  dtc.DtcTimestampToTime(td.DateTime),
			AtBidOrAsk: td.AtBidOrAsk,
			SymbolID:   td.SymbolID,
		}
		fmt.Printf("TRADE  %s\n", tick.String())
	})

	// Set up depth handler — logs and converts to models.DepthLevel
	client.SetDepthHandler(func(dd *dtc.DepthData) {
		level := models.DepthLevel{
			Symbol:             dd.Symbol,
			Side:               dd.Side,
			Price:              dd.Price,
			Quantity:           dd.Quantity,
			NumOrders:          dd.NumOrders,
			Level:              dd.Level,
			UpdateType:         dd.UpdateType,
			FinalUpdateInBatch: dd.FinalUpdateInBatch,
			Timestamp:          dtc.DtcTimestampToTime(dd.DateTime),
			SymbolID:           dd.SymbolID,
		}
		fmt.Printf("DEPTH  %s\n", level.String())
	})

	// Connect
	if err := client.Connect(); err != nil {
		slog.Error("failed to connect", "error", err)
		os.Exit(1)
	}

	// Subscribe to market data (Time & Sales) and market depth
	for _, s := range symbols {
		sid, err := client.SubscribeMarketData(s.Symbol, s.Exchange)
		if err != nil {
			slog.Error("subscribe market data failed", "symbol", s.Symbol, "error", err)
		}

		did, err := client.SubscribeMarketDepth(s.Symbol, s.Exchange, 10)
		if err != nil {
			slog.Error("subscribe market depth failed", "symbol", s.Symbol, "error", err)
		}

		slog.Info("subscribed",
			"symbol", s.Symbol,
			"exchange", s.Exchange,
			"dataSymbolID", sid,
			"depthSymbolID", did,
		)
	}

	// Handle graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-sigCh
		slog.Info("received signal, shutting down", "signal", sig)
		client.Disconnect()
		os.Exit(0)
	}()

	// Run message loop (blocks)
	slog.Info("running message loop — press Ctrl+C to stop")
	client.RunMessageLoop()
}

// parseSymbolsEnv parses the DTC_SYMBOLS environment variable format "SYM1:EXCH1,SYM2:EXCH2".
func parseSymbolsEnv(env string) []struct {
	Symbol   string
	Exchange string
} {
	var result []struct {
		Symbol   string
		Exchange string
	}
	for _, pair := range splitComma(env) {
		sym, exch := splitColon(pair)
		if sym != "" {
			result = append(result, struct {
				Symbol   string
				Exchange string
			}{sym, exch})
		}
	}
	if len(result) == 0 {
		result = append(result, struct {
			Symbol   string
			Exchange string
		}{"ESM25", "CME"})
	}
	return result
}

func splitComma(s string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ',' {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	parts = append(parts, s[start:])
	return parts
}

func splitColon(s string) (string, string) {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			return s[:i], s[i+1:]
		}
	}
	return s, "CME"
}