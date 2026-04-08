# GoLang Sierra Chart Data Bridge Clients

A Go client application for connecting to Sierra Chart's DTC (Data Trade Client) server to receive real-time market data, including Time & Sales (trades) and Market Depth (order book) updates.

## Overview

This application establishes a connection to a Sierra Chart DTC server, subscribes to specified financial instruments (symbols), and processes incoming trade and depth data. It converts the raw DTC protocol messages into clean Go structs (`models.Tick` and `models.DepthLevel`) and outputs them to the console.

The client is designed to be lightweight and extensible, making it suitable for integration into larger trading systems, data pipelines, or real-time analytics applications.

## Features

- **Real-time Market Data**: Subscribes to Time & Sales (trade ticks) for specified symbols.
- **Market Depth**: Retrieves order book data with configurable depth levels.
- **Configurable Connection**: Supports environment variable-based configuration for host, port, credentials, and symbols.
- **Structured Logging**: Uses Go's `slog` for informative logging.
- **Graceful Shutdown**: Handles SIGINT/SIGTERM signals for clean disconnection.
- **Clean Data Models**: Provides consumer-friendly Go structs for downstream processing.

## Prerequisites

- Go 1.22 or later
- Access to a Sierra Chart DTC server (typically running on port 11099 by default)

Step-by-Step Sierra server config;
1. Verify Sierra Chart is running
The DTC server only runs while Sierra Chart is open. Make sure the application is launched before running databridge.exe.
2. Enable the DTC server in Sierra Chart
Go to: Global Settings → Data/Trade Service Settings → Sierra Chart DTC Protocol Server

Set Server Enabled → Yes
Set Port → 11099 (must match what your client uses)
Click OK and restart Sierra Chart


 Check for this 
check if everything is functioning well {PS  .\databridge.exe
time=2026-04-08T18:04:52.378+02:00 level=INFO msg="=== Go Data Bridge — Sierra Chart DTC Client ==="
time=2026-04-08T18:04:52.379+02:00 level=INFO msg="connecting to DTC server" address=127.0.0.1:11099
time=2026-04-08T18:04:52.379+02:00 level=INFO msg="connection state changed" from=DISCONNECTED to=CONNECTING
time=2026-04-08T18:04:52.383+02:00 level=INFO msg="connection state changed" from=CONNECTING to=ENCODING
time=2026-04-08T18:04:52.384+02:00 level=INFO msg="encoding negotiated" encoding=BINARY
time=2026-04-08T18:04:52.386+02:00 level=INFO msg="connection state changed" from=ENCODING to=LOGGING_IN
time=2026-04-08T18:04:52.387+02:00 level=INFO msg="logged in to DTC server" server="SC DTC Server. Build=55966" market_data=true market_depth=true trading=false
time=2026-04-08T18:04:52.388+02:00 level=INFO msg="connection state changed" from=LOGGING_IN to=CONNECTED
time=2026-04-08T18:04:52.391+02:00 level=INFO msg="subscribed to market data" symbol=ESM25 exchange=CME symbolID=1
time=2026-04-08T18:04:52.392+02:00 level=INFO msg="subscribed to market depth" symbol=ESM25 exchange=CME symbolID=2 numLevels=10
time=2026-04-08T18:04:52.393+02:00 level=INFO msg=subscribed symbol=ESM25 exchange=CME dataSymbolID=1 depthSymbolID=2
time=2026-04-08T18:04:52.393+02:00 level=INFO msg="subscribed to market data" symbol=NQM25 exchange=CME symbolID=3
time=2026-04-08T18:04:52.393+02:00 level=INFO msg="subscribed to market depth" symbol=NQM25 exchange=CME symbolID=4 numLevels=10
time=2026-04-08T18:04:52.393+02:00 level=INFO msg=subscribed symbol=NQM25 exchange=CME dataSymbolID=3 depthSymbolID=4
time=2026-04-08T18:04:52.394+02:00 level=INFO msg="running message loop — press Ctrl+C to stop"}


 which is this 
 Your connection is fully functional. Here's what the logs confirm:
StageStatusTCP connection to 127.0.0.1:11099✅
 ConnectedEncoding negotiated (BINARY)✅
  SuccessLogged in to SC DTC Server (Build 55966)✅
   AuthenticatedMarket Data access✅
    EnabledMarket Depth access✅
     EnabledESM25 (ES June 2025 Futures) subscribed✅
      Data + Depth (10 levels)NQM25 (NQ June 2025 Futures) subscribed✅
       Data + Depth (10 levels)Message loop running✅
        Live & listening


## Installation

1. Clone the repository:
   ```bash
   git clone https://github.com/gocitygroup/GoLangSierraChartDataBridgeClients.git
   cd databridge
   ```

2. Install dependencies (if any):
   ```bash
   go mod tidy
   ```

## Configuration

The application can be configured using environment variables:

- `DTC_HOST`: DTC server hostname or IP address (default: localhost)
- `DTC_PORT`: DTC server port (default: 11099)
- `DTC_USERNAME`: Username for authentication (optional)
- `DTC_PASSWORD`: Password for authentication (optional)
- `DTC_SYMBOLS`: Comma-separated list of symbols in the format `SYMBOL:EXCHANGE` (default: "ESM25:CME,NQM25:CME")

Example:
```bash
export DTC_HOST=your-dtc-server.com
export DTC_PORT=11099
export DTC_USERNAME=your_username
export DTC_PASSWORD=your_password
export DTC_SYMBOLS="AAPL:NASDAQ,GOOGL:NASDAQ"
```

## Building

Build the application:
```bash
go build -o databridge main.go
```

## Running

Run the built executable:
```bash
./databridge
```

Or run directly with Go:
```bash
go run main.go
```

The application will connect to the DTC server, subscribe to the configured symbols, and start printing trade and depth updates to the console.

Example output:
```
TRADE  BID ESM25  price=    5000.0000  vol=       1  @ 14:30:15.123
DEPTH  ASK ESM25  price=    5000.2500  qty=      10  @ 14:30:15.124
```

## Usage

The application is primarily designed as a data bridge. To integrate it into your system:

1. Implement custom handlers for `TradeHandler` and `DepthHandler` instead of the default console output.
2. Modify the data models in the `models` package as needed.
3. Extend the client for additional DTC protocol features.

## Project Structure

- `main.go`: Application entry point and main logic.
- `dtc/`: DTC protocol implementation.
  - `client.go`: High-level client interface.
  - `connection.go`: Network connection handling.
  - `parser.go`: Message parsing logic.
  - `protocol.go`: DTC protocol constants and types.
- `models/`: Domain data models.
  - `tick.go`: Trade tick data structure.
  - `depth.go`: Market depth data structure.

## Contributing

Contributions are welcome! Please feel free to submit issues, feature requests, or pull requests.

git remote add origin https://github.com/gocitygroup/GoLangSierraChartDataBridgeClients.git
git branch -M main
git push -u origin main

## License

This project is licensed under the MIT License - see the LICENSE file for details.