# Expert Grid Trading Bot — Arsitektur MVC (Go + Gate.io)

> Dokumen ini mendefinisikan struktur folder projek **Model-View-Controller** untuk
> Expert Grid Crypto Spot Bot yang berinteraksi dengan Gate.io melalui
> `gateapi-go` (REST API v4) dan `gatews` (WebSocket v4).

---

## Daftar Isi

1. [Pohon Struktur Folder](#pohon-struktur-folder)
2. [Penjelasan Layer MVC](#penjelasan-layer-mvc)
3. [Detail Setiap Package](#detail-setiap-package)
4. [Mapping Drawio → Kode](#mapping-drawio--kode)
5. [Dependency Graph](#dependency-graph)
6. [Alur Eksekusi Utama](#alur-eksekusi-utama)
7. [Referensi API Gate.io](#referensi-api-gateio)

---

## Pohon Struktur Folder

```
flows/
├── main.go
├── go.mod
├── go.sum
├── .env
│
├── config/
│   └── config.go
│
├── model/
│   ├── grid.go
│   ├── order.go
│   ├── trade.go
│   ├── balance.go
│   ├── pnl.go
│   └── state.go
│
├── controller/
│   ├── bot.go
│   ├── setup_controller.go
│   ├── grid_controller.go
│   ├── monitor_controller.go
│   ├── order_controller.go
│   ├── risk_controller.go
│   └── pnl_controller.go
│
├── view/
│   ├── logger.go
│   └── dashboard.go
│
├── service/
│   ├── gate_rest.go
│   ├── gate_ws.go
│   └── state_store.go
│
├── strategy/
│   ├── calculator.go
│   ├── adaptive.go
│   └── volatility.go
│
└── util/
    ├── decimal.go
    ├── gate_errors.go
    └── retry.go
```

---

## Penjelasan Layer MVC

| Layer          | Folder         | Tanggung Jawab                                                                            |
|----------------|----------------|-------------------------------------------------------------------------------------------|
| **Model**      | `model/`       | Struct data murni menggunakan `decimal.Decimal`: grid level, order, trade, balance, PnL, state |
| **View**       | `view/`        | Output ke user: console log terformat, dashboard PnL live                                 |
| **Controller** | `controller/`  | Logika bisnis inti: setup, kalkulasi grid, monitoring loop, eksekusi order, risk mgmt      |
| **Service**    | `service/`     | Wrapper terhadap SDK Gate.io (REST + WebSocket) + state persistence, bisa di-mock          |
| **Strategy**   | `strategy/`    | Algoritma murni: kalkulasi grid spacing, adaptive volatility, pengukuran ATR              |
| **Config**     | `config/`      | Parsing `.env` / parameter runtime, struct konfigurasi                                    |
| **Util**       | `util/`        | Fungsi bantu: decimal precision, Gate.io error label handling, retry logic                 |

---

## Detail Setiap Package

### `config/config.go`

```go
package config

import "github.com/shopspring/decimal"

type Config struct {
    APIKey            string
    APISecret         string
    Pairs             []string
    UpperPrice        decimal.Decimal
    LowerPrice        decimal.Decimal
    GridCount         int
    CapitalUSDT       decimal.Decimal
    RiskPercentage    decimal.Decimal
    VolatilityFactor  decimal.Decimal
    MaxDrawdownPct    decimal.Decimal
    PollingIntervalMs int
    StateFilePath     string
}
```

Sumber nilai:
- File `.env` di root `flows/`
- Bisa di-override via CLI flag
- `StateFilePath` default: `./grid_state.json`

---

### `model/grid.go`

```go
package model

import (
    "sync"
    "github.com/shopspring/decimal"
)

type GridLevel struct {
    Index       int             `json:"index"`
    Price       decimal.Decimal `json:"price"`
    Side        string          `json:"side"`
    Amount      decimal.Decimal `json:"amount"`
    OrderID     string          `json:"order_id"`
    Status      string          `json:"status"`
    Filled      decimal.Decimal `json:"filled"`
    PairPrice   decimal.Decimal `json:"pair_price"`
}

type GridState struct {
    mu           sync.RWMutex
    Pair         string          `json:"pair"`
    Levels       []GridLevel     `json:"levels"`
    CurrentPrice decimal.Decimal `json:"current_price"`
    IsActive     bool            `json:"is_active"`
    PairInfo     PairConstraint  `json:"pair_info"`
}

type PairConstraint struct {
    AmountPrecision int32           `json:"amount_precision"`
    PricePrecision  int32           `json:"price_precision"`
    MinBaseAmount   decimal.Decimal `json:"min_base_amount"`
    MinQuoteAmount  decimal.Decimal `json:"min_quote_amount"`
    FeeRate         decimal.Decimal `json:"fee_rate"`
}
```

Representasi satu "jaring" grid:
- Setiap `GridLevel` merepresentasikan satu titik harga (buy/sell)
- `GridState` menyimpan keseluruhan state grid untuk satu pair
- `sync.RWMutex` untuk keamanan akses konkuren pada multi-pair
- `PairConstraint` menyimpan aturan precision dan minimum dari Gate.io `CurrencyPair`
- Semua field numerik menggunakan `decimal.Decimal` bukan `float64`
- Semua struct memiliki JSON tag untuk serialisasi state persistence

---

### `model/order.go`

```go
package model

import "github.com/shopspring/decimal"

type OrderRequest struct {
    Pair        string
    Side        string
    Price       decimal.Decimal
    Amount      decimal.Decimal
    Type        string
    TimeInForce string
}

type OrderResult struct {
    OrderID      string
    Status       string
    FilledAmount decimal.Decimal
    FilledTotal  decimal.Decimal
    Left         decimal.Decimal
    AvgPrice     decimal.Decimal
    Fee          decimal.Decimal
    FeeCurrency  string
}
```

Mapping langsung ke `gateapi.Order`:
- `Side` → `"buy"` / `"sell"`
- `Type` → `"limit"` / `"market"`
- `TimeInForce` → `"gtc"` / `"ioc"` / `"poc"`
- Konversi `gateapi.Order` (string fields) → `OrderResult` (decimal fields) dilakukan di `service/gate_rest.go`

---

### `model/trade.go`

```go
package model

import (
    "time"
    "github.com/shopspring/decimal"
)

type TradeRecord struct {
    OrderID     string          `json:"order_id"`
    Pair        string          `json:"pair"`
    Side        string          `json:"side"`
    Price       decimal.Decimal `json:"price"`
    Amount      decimal.Decimal `json:"amount"`
    Fee         decimal.Decimal `json:"fee"`
    FeeCurrency string          `json:"fee_currency"`
    Timestamp   time.Time       `json:"timestamp"`
    GridIndex   int             `json:"grid_index"`
}
```

---

### `model/balance.go`

```go
package model

import "github.com/shopspring/decimal"

type Balance struct {
    Currency  string          `json:"currency"`
    Available decimal.Decimal `json:"available"`
    Locked    decimal.Decimal `json:"locked"`
}

type PortfolioSnapshot struct {
    USDT       Balance         `json:"usdt"`
    BaseAsset  Balance         `json:"base_asset"`
    TotalValue decimal.Decimal `json:"total_value"`
    Timestamp  int64           `json:"timestamp"`
}
```

Mapping ke `gateapi.SpotAccount`:
- `Available` → `decimal.RequireFromString(SpotAccount.Available)`
- `Locked` → `decimal.RequireFromString(SpotAccount.Locked)`

---

### `model/pnl.go`

```go
package model

import "github.com/shopspring/decimal"

type PnLReport struct {
    Pair             string          `json:"pair"`
    TotalProfit      decimal.Decimal `json:"total_profit"`
    RealizedProfit   decimal.Decimal `json:"realized_profit"`
    UnrealizedProfit decimal.Decimal `json:"unrealized_profit"`
    TotalFees        decimal.Decimal `json:"total_fees"`
    NetProfit        decimal.Decimal `json:"net_profit"`
    TotalTrades      int             `json:"total_trades"`
    WinTrades        int             `json:"win_trades"`
    LossTrades       int             `json:"loss_trades"`
    ROI              decimal.Decimal `json:"roi"`
    MaxDrawdown      decimal.Decimal `json:"max_drawdown"`
    StartedAt        int64           `json:"started_at"`
    LastUpdated      int64           `json:"last_updated"`
}
```

Perbedaan dari versi sebelumnya:
- Tambah `TotalFees` untuk akumulasi biaya trading Gate.io
- Tambah `NetProfit` = `RealizedProfit - TotalFees`
- Semua field numerik menggunakan `decimal.Decimal`

---

### `model/state.go`

```go
package model

type BotState struct {
    Version    string                `json:"version"`
    Grids      map[string]*GridState `json:"grids"`
    Trades     []TradeRecord         `json:"trades"`
    PnL        map[string]*PnLReport `json:"pnl"`
    LastSavedAt int64                `json:"last_saved_at"`
}
```

Fungsi:
- Menyimpan seluruh state bot ke disk (JSON) agar bisa dipulihkan saat restart/crash
- Key dari map `Grids` dan `PnL` adalah nama pair (misal `"BTC_USDT"`)
- `Version` untuk kompatibilitas format saat upgrade

---

### `service/gate_rest.go`

```go
package service

import (
    "context"
    "net/http"
    "github.com/gateio/gateapi-go/v7"
    "github.com/shopspring/decimal"
)

type GateREST struct {
    client *gateapi.APIClient
    ctx    context.Context
}

func NewGateREST(apiKey, apiSecret string) *GateREST

func (g *GateREST) GetTicker(pair string) (gateapi.Ticker, error)
func (g *GateREST) GetCurrencyPair(pair string) (gateapi.CurrencyPair, error)
func (g *GateREST) GetBalance(currency string) ([]gateapi.SpotAccount, error)
func (g *GateREST) GetFee(pair string) (gateapi.SpotFee, error)

func (g *GateREST) CreateLimitOrder(pair, side string, amount, price decimal.Decimal) (gateapi.Order, error)
func (g *GateREST) CreateMarketOrder(pair, side string, amount decimal.Decimal) (gateapi.Order, error)
func (g *GateREST) CreateBatchOrders(orders []gateapi.Order) ([]gateapi.BatchOrder, error)

func (g *GateREST) CancelOrder(orderID, pair string) (gateapi.Order, error)
func (g *GateREST) CancelAllOrders(pair string) ([]gateapi.CancelOrderResult, error)

func (g *GateREST) GetOrder(orderID, pair string) (gateapi.Order, error)
func (g *GateREST) ListOpenOrders(pair string) ([]gateapi.OpenOrders, error)
func (g *GateREST) GetMyTrades(pair string) ([]gateapi.Trade, error)

func (g *GateREST) ListCandlesticks(pair, interval string, limit int) ([][]string, error)
```

Inisialisasi context autentikasi menggunakan:
```go
ctx := context.WithValue(context.Background(),
    gateapi.ContextGateAPIV4,
    gateapi.GateAPIV4{
        Key:    apiKey,
        Secret: apiSecret,
    },
)
```

Perbedaan dari versi sebelumnya:
- Return value `gateapi.Order` (bukan pointer `*gateapi.Order`) sesuai SDK asli
- Parameter amount/price menggunakan `decimal.Decimal`, konversi ke `string` dilakukan di dalam fungsi
- Tambah `CreateBatchOrders()` untuk pasang hingga 10 order per request (menghindari rate limit)
- Tambah `GetFee()` untuk query fee rate pair
- Tambah `ListCandlesticks()` untuk data volatilitas
- Setiap fungsi internal menangani error `GateAPIError` via `util/gate_errors.go`

---

### `service/gate_ws.go`

```go
package service

import (
    gatews "github.com/gateio/gatews/go"
)

type GateWS struct {
    ws *gatews.WsService
}

func NewGateWS(apiKey, apiSecret string) (*GateWS, error)
func (g *GateWS) SubscribeTicker(pairs []string, callback func(gatews.SpotTickerMsg))
func (g *GateWS) SubscribeOrderUpdate(pairs []string, callback func([]gatews.SpotOrderMsg))
func (g *GateWS) SubscribeUserTrades(pairs []string, callback func(gatews.SpotUserTradesMsg))
func (g *GateWS) SubscribeBalance(callback func(gatews.SpotBalancesMsg))
func (g *GateWS) SubscribeBookTicker(pairs []string, callback func(gatews.SpotBookTickerMsg))
func (g *GateWS) SubscribeCandlestick(pairs []string, callback func(gatews.SpotCandleUpdateMsg))
func (g *GateWS) Status() string
func (g *GateWS) Close()
```

Channel WebSocket yang digunakan:
| Kegunaan                   | Channel Constant               |
|----------------------------|--------------------------------|
| Harga real-time            | `gatews.ChannelSpotTicker`     |
| Best bid/ask               | `gatews.ChannelSpotBookTicker` |
| Status order               | `gatews.ChannelSpotOrder`      |
| Trade terjadi              | `gatews.ChannelSpotUserTrade`  |
| Perubahan balance          | `gatews.ChannelSpotBalance`    |
| Candlestick (volatilitas)  | `gatews.ChannelSpotCandleStick`|

Perbedaan dari versi sebelumnya:
- Tambah `SubscribeCandlestick()` untuk feed data volatilitas real-time

---

### `service/state_store.go`

```go
package service

import "flows/model"

type StateStore struct {
    filePath string
}

func NewStateStore(filePath string) *StateStore
func (s *StateStore) Save(state *model.BotState) error
func (s *StateStore) Load() (*model.BotState, error)
func (s *StateStore) Exists() bool
```

Fungsi:
- Serialisasi `BotState` ke file JSON
- Deserialisasi file JSON kembali ke `BotState` saat startup
- Dipanggil secara periodik (setiap ada perubahan state) dan saat graceful shutdown

---

### `strategy/calculator.go`

```go
package strategy

import (
    "github.com/shopspring/decimal"
    "flows/model"
)

type GridCalculation struct {
    Levels        []model.GridLevel
    GridSpacing   decimal.Decimal
    AmountPerGrid decimal.Decimal
    TotalBuyQty   decimal.Decimal
    TotalSellQty  decimal.Decimal
}

func CalculateGrid(
    upper, lower decimal.Decimal,
    count int,
    capital decimal.Decimal,
    currentPrice decimal.Decimal,
    constraint model.PairConstraint,
) (*GridCalculation, error)

func CalculateAmountPerGrid(
    capital decimal.Decimal,
    count int,
    price decimal.Decimal,
    constraint model.PairConstraint,
) decimal.Decimal

func RoundToConstraint(value decimal.Decimal, precision int32) decimal.Decimal

func ValidateGridLevel(level model.GridLevel, constraint model.PairConstraint) error
```

Logika:
- `GridSpacing = (UpperPrice - LowerPrice) / GridCount`
- `AmountPerGrid = (Capital / GridCount) / level.Price`
- Titik di bawah `CurrentPrice` → limit buy
- Titik di atas `CurrentPrice` → limit sell (menggunakan koin dari initial buy)

Perbedaan dari versi sebelumnya:
- Menerima `PairConstraint` untuk validasi precision
- `RoundToConstraint()` membulatkan harga/amount sesuai `AmountPrecision` / `PricePrecision`
- `ValidateGridLevel()` memvalidasi bahwa setiap level memenuhi `MinBaseAmount` dan `MinQuoteAmount`
- Mengembalikan `error` jika grid level tidak valid (misal amount terlalu kecil)

---

### `strategy/adaptive.go`

```go
package strategy

import "github.com/shopspring/decimal"

func AdjustSpacingByVolatility(baseSpacing, volatilityFactor, currentATR decimal.Decimal) decimal.Decimal
func ShouldExpandGrid(currentPrice, upperBound, lowerBound decimal.Decimal, threshold decimal.Decimal) bool
func RecalculateRiskExposure(capital, riskPct, drawdown decimal.Decimal) decimal.Decimal
```

Fitur:
- Jarak grid diperbesar saat volatilitas tinggi
- Jarak grid dikecilkan saat pasar tenang
- Memberikan sinyal apakah grid perlu diperluas

---

### `strategy/volatility.go`

```go
package strategy

import "github.com/shopspring/decimal"

type CandleData struct {
    High  decimal.Decimal
    Low   decimal.Decimal
    Close decimal.Decimal
}

func CalculateATR(candles []CandleData, period int) decimal.Decimal
func CalculateVolatilityScore(atr, currentPrice decimal.Decimal) decimal.Decimal
```

Fungsi:
- Menghitung ATR (Average True Range) dari data candlestick Gate.io
- `CalculateVolatilityScore()` menormalisasi ATR relatif terhadap harga saat ini
- Input dari `GateREST.ListCandlesticks()` atau `GateWS.SubscribeCandlestick()`

---

### `controller/bot.go`

```go
package controller

import (
    "context"
    "sync"
    "flows/config"
    "flows/model"
    "flows/service"
    "flows/strategy"
)

type GridBot struct {
    cfg        *config.Config
    rest       *service.GateREST
    ws         *service.GateWS
    store      *service.StateStore
    state      *model.BotState
    grids      map[string]*model.GridState
    mu         sync.RWMutex
    ctx        context.Context
    cancel     context.CancelFunc
}

func NewGridBot(cfg *config.Config) (*GridBot, error)
func (c *GridBot) Run() error
func (c *GridBot) Shutdown() error
```

Fungsi:
- `NewGridBot()` menginisialisasi semua service dan memulihkan state jika ada
- `Run()` menjalankan alur utama: Setup → Grid → Monitoring
- `Shutdown()` melakukan graceful shutdown: simpan state, cancel semua order, tutup WS
- `grids` menyimpan state per pair untuk multi-pair support
- `ctx` + `cancel` untuk graceful shutdown via OS signal

---

### `controller/setup_controller.go`

```go
package controller

func (c *GridBot) Setup() error
func (c *GridBot) RecoverState() error
func (c *GridBot) SyncWithExchange() error
func (c *GridBot) ValidateConfig() error
```

Drawio node: **START** → **1. Setup Parameter**

Tahapan:
1. `ValidateConfig()` — Validasi semua parameter konfigurasi
2. `RecoverState()` — Cek apakah ada state tersimpan di disk
   - Jika ada → muat state, lanjut ke `SyncWithExchange()`
   - Jika tidak → lanjut setup baru
3. `SyncWithExchange()` — Sinkronisasi state lokal dengan order aktif di Gate.io
   - Panggil `GateREST.ListOpenOrders()` untuk setiap pair
   - Bandingkan dengan `GridState.Levels` dari state tersimpan
   - Update status level yang sudah terisi selama bot offline
4. Validasi pair via `GateREST.GetCurrencyPair()` → simpan `PairConstraint`
5. Ambil fee rate via `GateREST.GetFee()` → simpan ke `PairConstraint.FeeRate`
6. Ambil harga terakhir via `GateREST.GetTicker()`
7. Cek saldo USDT via `GateREST.GetBalance("USDT")`
8. Hitung grid via `strategy.CalculateGrid()` dengan `PairConstraint`

---

### `controller/grid_controller.go`

```go
package controller

func (c *GridBot) InitializeGrid() error
func (c *GridBot) InitialBuy() error
func (c *GridBot) VerifyInitialBuy() error
func (c *GridBot) PlaceInitialOrders() error
```

Drawio nodes: **2. Algoritma Kalkulasi** → **Initial Buy** → **Limit Orders**

Tahapan:
1. `InitialBuy()` — Market buy untuk mengisi koin yang akan dijual di sisi atas grid
   - Menggunakan `GateREST.CreateMarketOrder(pair, "buy", amount)`
2. `VerifyInitialBuy()` — Verifikasi jumlah koin yang diterima setelah market buy
   - Panggil `GateREST.GetBalance(baseCurrency)` untuk cek saldo aktual
   - Bandingkan dengan jumlah yang diharapkan (memperhitungkan slippage)
   - Jika koin kurang dari ekspektasi → sesuaikan jumlah sell orders
3. `PlaceInitialOrders()` — Pasang semua limit order menggunakan batch
   - Kelompokkan order per 10 → `GateREST.CreateBatchOrders()`
   - Level di bawah harga saat ini → limit buy
   - Level di atas harga saat ini → limit sell
   - Setiap order divalidasi terhadap `PairConstraint` sebelum dikirim
4. Simpan state ke disk setelah semua order terpasang

---

### `controller/monitor_controller.go`

```go
package controller

import "github.com/shopspring/decimal"

func (c *GridBot) StartMonitoring() error
func (c *GridBot) handlePriceUpdate(pair string, price decimal.Decimal)
func (c *GridBot) handleOrderFilled(orders []gatews.SpotOrderMsg)
func (c *GridBot) checkGridBoundary(pair string, currentPrice decimal.Decimal) string
func (c *GridBot) periodicOrderSync() error
func (c *GridBot) periodicStateSave() error
```

Drawio node: **3. MONITORING LOOP**

Mekanisme:
1. Subscribe WebSocket channel `spot.tickers`, `spot.orders`, dan `spot.candlesticks`
2. Pada setiap update harga:
   - Cek apakah harga menyentuh level grid buy/sell
   - Jika order terisi (dari WS order update) → trigger `handleOrderFilled`
3. `checkGridBoundary` mengembalikan:
   - `"in_range"` → lanjut monitoring
   - `"above_range"` → semua sell terisi, masuk IDLE
   - `"below_range"` → semua buy terisi, masuk IDLE
4. **`periodicOrderSync()`** — Fallback REST polling setiap 30 detik
   - Untuk setiap order aktif di `GridState`, panggil `GateREST.GetOrder()`
   - Jika order sudah terisi tapi belum terdeteksi via WS → proses manual
   - Mengatasi edge case WebSocket disconnect yang melewatkan event
5. **`periodicStateSave()`** — Simpan state ke disk setiap 60 detik

---

### `controller/order_controller.go`

```go
package controller

func (c *GridBot) ExecuteBuy(level *model.GridLevel) error
func (c *GridBot) ExecuteSell(level *model.GridLevel) error
func (c *GridBot) HandlePartialFill(order *model.OrderResult, level *model.GridLevel) error
func (c *GridBot) UpdateGridAfterBuy(level *model.GridLevel) error
func (c *GridBot) UpdateGridAfterSell(level *model.GridLevel) error
func (c *GridBot) handleOrderError(err error, level *model.GridLevel) error
```

Drawio nodes: **EXECUTE BUY/SELL** → **Update Grid**

Logika inti grid trading:
1. Saat **sell terpenuhi** di level N:
   - Catat profit (selisih harga sell - buy sebelumnya) **dikurangi fee**
   - Pasang limit **buy baru** 1 level di bawah
   - Validasi amount terhadap `PairConstraint` sebelum submit
   - Jika volatilitas naik → sesuaikan spacing via `strategy.AdjustSpacingByVolatility()`
2. Saat **buy terpenuhi** di level N:
   - Pasang limit **sell baru** 1 level di atas
   - Validasi amount terhadap `PairConstraint` sebelum submit
   - Jika volatilitas naik → sesuaikan spacing via `strategy.AdjustSpacingByVolatility()`
3. **Partial fill** ditangani:
   - Cek `order.Left` → jika masih ada sisa, order tetap aktif
   - Update `GridLevel.Filled` secara inkremental
4. **`handleOrderError()`** menangani error spesifik Gate.io:
   - `BALANCE_NOT_ENOUGH` → kurangi amount dan retry
   - `AMOUNT_TOO_SMALL` → skip level ini, log warning
   - `ORDER_NOT_FOUND` / `ORDER_CLOSED` → sinkronisasi state
   - `TOO_MANY_REQUESTS` → backoff dan retry via `util/retry.go`
   - `INVALID_PARAM_VALUE` → log error detail, jangan retry
5. Simpan state ke disk setelah setiap perubahan grid

---

### `controller/risk_controller.go`

```go
package controller

func (c *GridBot) CheckRisk() (action string)
func (c *GridBot) HandleMaxDrawdown() error
func (c *GridBot) ReduceExposure() error
func (c *GridBot) PauseTrading() error
func (c *GridBot) ResumeTrading() error
```

Drawio nodes: **RISK MANAGEMENT** + **IDLE / PAUSE**

Kondisi trigger:
| Kondisi                            | Aksi                                    |
|------------------------------------|------------------------------------------|
| Drawdown > `MaxDrawdownPct`        | `HandleMaxDrawdown()` → stop sementara   |
| Harga keluar range grid            | `PauseTrading()` → IDLE state            |
| Harga kembali ke range             | `ResumeTrading()` → kembali monitoring   |
| Unrealized loss tinggi             | `ReduceExposure()` → kurangi order aktif |

---

### `controller/pnl_controller.go`

```go
package controller

func (c *GridBot) RecordTrade(trade model.TradeRecord)
func (c *GridBot) CalculatePnL() *model.PnLReport
func (c *GridBot) GetPnLByPair(pair string) *model.PnLReport
```

Drawio node: **PnL Dashboard**

Menghitung:
- Realized profit dari setiap pasangan buy-sell yang sukses
- `TotalFees` dari akumulasi `TradeRecord.Fee` setiap transaksi
- `NetProfit = RealizedProfit - TotalFees`
- Unrealized profit berdasarkan harga saat ini vs posisi terbuka
- ROI = `NetProfit / CapitalUSDT * 100`
- Max drawdown tracking

---

### `view/logger.go`

```go
package view

func LogSetup(cfg *config.Config)
func LogGridCreated(levels []model.GridLevel)
func LogOrderPlaced(side, pair string, price, amount decimal.Decimal)
func LogOrderFilled(orderID, side string, price, amount, profit decimal.Decimal)
func LogRiskEvent(event string, details map[string]interface{})
func LogPnL(report *model.PnLReport)
func LogError(context string, err error)
func LogStateRecovered(pairCount, orderCount int)
func LogGateError(label, message string)
```

---

### `view/dashboard.go`

```go
package view

func PrintDashboard(state *model.GridState, pnl *model.PnLReport)
func PrintGridTable(levels []model.GridLevel, currentPrice decimal.Decimal)
func PrintTradeHistory(trades []model.TradeRecord)
```

Output konsol terformat:
- Tabel grid levels dengan status (pending/filled/cancelled)
- Ringkasan PnL real-time termasuk fee dan net profit
- Riwayat trade terakhir

---

### `util/decimal.go`

```go
package util

import "github.com/shopspring/decimal"

func FormatPrice(price decimal.Decimal, precision int32) string
func FormatAmount(amount decimal.Decimal, precision int32) string
func ParseDecimal(s string) decimal.Decimal
func DecimalToString(d decimal.Decimal) string
func RoundDown(d decimal.Decimal, precision int32) decimal.Decimal
```

Penting:
- Gate.io mengembalikan harga/jumlah sebagai `string`
- Semua konversi dari SDK string ke internal decimal dilakukan melalui fungsi ini
- `RoundDown()` selalu membulatkan ke bawah untuk menghindari order ditolak

---

### `util/gate_errors.go`

```go
package util

import "github.com/gateio/gateapi-go/v7"

type ErrorAction string

const (
    ActionRetry     ErrorAction = "retry"
    ActionSkip      ErrorAction = "skip"
    ActionSync      ErrorAction = "sync"
    ActionFatal     ErrorAction = "fatal"
    ActionReduceQty ErrorAction = "reduce_qty"
)

func ClassifyGateError(err error) (label string, action ErrorAction)
func IsBalanceNotEnough(err error) bool
func IsAmountTooSmall(err error) bool
func IsRateLimitError(err error) bool
func IsOrderNotFound(err error) bool
func IsOrderClosed(err error) bool
func IsInvalidParam(err error) bool
```

Mapping error label Gate.io ke aksi:
| Label                  | ErrorAction   | Deskripsi                               |
|------------------------|---------------|-----------------------------------------|
| `BALANCE_NOT_ENOUGH`   | `reduce_qty`  | Kurangi jumlah order dan coba lagi      |
| `AMOUNT_TOO_SMALL`     | `skip`        | Skip level, jumlah di bawah minimum     |
| `TOO_MANY_REQUESTS`    | `retry`       | Tunggu dan retry dengan backoff         |
| `ORDER_NOT_FOUND`      | `sync`        | Order sudah terisi/cancel, sync state   |
| `ORDER_CLOSED`         | `sync`        | Order sudah selesai, sync state         |
| `INVALID_PARAM_VALUE`  | `fatal`       | Parameter salah, jangan retry           |
| (lainnya)              | `retry`       | Default: retry 3x dengan backoff        |

---

### `util/retry.go`

```go
package util

import "time"

type RetryConfig struct {
    MaxRetries     int
    InitialDelay   time.Duration
    MaxDelay       time.Duration
    BackoffFactor  float64
}

func DefaultRetryConfig() RetryConfig

func RetryWithBackoff(cfg RetryConfig, fn func() error) error
```

---

## Mapping Drawio → Kode

```
┌─────────────────────────────────────┬──────────────────────────────────────────────────┐
│         Drawio Node                 │         File / Function                          │
├─────────────────────────────────────┼──────────────────────────────────────────────────┤
│ START                               │ main.go → main()                                 │
│                                     │ controller/bot.go → NewGridBot(), Run()           │
│ (State Recovery)                    │ controller/setup_controller.go                    │
│                                     │   → RecoverState(), SyncWithExchange()            │
│ 1. Setup Parameter                  │ controller/setup_controller.go → Setup()          │
│ 2. Algoritma Kalkulasi              │ strategy/calculator.go → CalculateGrid()          │
│    & Adaptive Grid                  │ strategy/adaptive.go                              │
│                                     │ strategy/volatility.go → CalculateATR()           │
│ Initial Buy                         │ controller/grid_controller.go                     │
│                                     │   → InitialBuy(), VerifyInitialBuy()              │
│ Limit Orders                        │ controller/grid_controller.go                     │
│                                     │   → PlaceInitialOrders() [via BatchOrders]        │
│ 3. MONITORING LOOP                  │ controller/monitor_controller.go                  │
│                                     │   → StartMonitoring(), periodicOrderSync()        │
│ EXECUTE SELL                        │ controller/order_controller.go                    │
│                                     │   → ExecuteSell(), handleOrderError()             │
│ EXECUTE BUY                         │ controller/order_controller.go                    │
│                                     │   → ExecuteBuy(), handleOrderError()              │
│ Update Grid (setelah sell)          │ controller/order_controller.go                    │
│                                     │   → UpdateGridAfterSell()                         │
│ Update Grid (setelah buy)           │ controller/order_controller.go                    │
│                                     │   → UpdateGridAfterBuy()                          │
│ RISK MANAGEMENT                     │ controller/risk_controller.go                     │
│                                     │   → CheckRisk(), HandleMaxDrawdown()              │
│ IDLE / PAUSE                        │ controller/risk_controller.go                     │
│                                     │   → PauseTrading(), ResumeTrading()               │
│ PnL Dashboard                       │ controller/pnl_controller.go                      │
│                                     │   → CalculatePnL() [termasuk fee]                 │
│                                     │ view/dashboard.go → PrintDashboard()              │
│ (Graceful Shutdown)                 │ controller/bot.go → Shutdown()                    │
│                                     │ service/state_store.go → Save()                   │
└─────────────────────────────────────┴──────────────────────────────────────────────────┘
```

---

## Dependency Graph

```mermaid
graph TD
    MAIN["main.go"] --> CONFIG["config/"]
    MAIN --> BOT["controller/bot.go"]

    BOT --> CTRL["controller/*"]
    BOT --> STORE["service/state_store.go"]

    CTRL --> MODEL["model/"]
    CTRL --> SVC["service/"]
    CTRL --> STRAT["strategy/"]
    CTRL --> VIEW["view/"]
    CTRL --> UTIL["util/"]

    SVC --> GATEREST["gateapi-go v7<br/>REST API"]
    SVC --> GATEWS["gatews/go<br/>WebSocket"]

    STRAT --> MODEL
    STRAT --> DECIMAL["shopspring/decimal"]

    MODEL --> DECIMAL

    VIEW --> MODEL
    VIEW --> CONFIG

    UTIL --> GATEREST
```

---

## Alur Eksekusi Utama

```mermaid
sequenceDiagram
    participant M as main.go
    participant B as GridBot
    participant SC as SetupController
    participant GC as GridController
    participant MC as MonitorController
    participant OC as OrderController
    participant RC as RiskController
    participant PC as PnLController
    participant REST as GateREST
    participant WS as GateWS
    participant SS as StateStore

    M->>B: NewGridBot(cfg)
    B->>SS: Load()
    alt State exists
        SS-->>B: BotState (recovered)
        B->>SC: SyncWithExchange()
        SC->>REST: ListOpenOrders()
        SC->>REST: GetOrder() per active order
    else No state
        B->>SC: Setup()
        SC->>REST: GetCurrencyPair()
        SC->>REST: GetFee()
        SC->>REST: GetTicker()
        SC->>REST: GetBalance("USDT")
    end

    B->>GC: InitializeGrid()
    GC->>GC: InitialBuy()
    GC->>REST: CreateMarketOrder("buy")
    GC->>GC: VerifyInitialBuy()
    GC->>REST: GetBalance(baseCurrency)
    GC->>GC: PlaceInitialOrders()
    GC->>REST: CreateBatchOrders() x ceil(N/10)
    GC->>SS: Save(state)

    B->>MC: StartMonitoring()
    MC->>WS: SubscribeTicker()
    MC->>WS: SubscribeOrderUpdate()
    MC->>WS: SubscribeCandlestick()

    loop Monitoring Loop
        WS-->>MC: ticker update
        MC->>RC: CheckRisk()

        alt Harga naik sentuh sell grid
            WS-->>MC: order filled (sell)
            MC->>OC: ExecuteSell()
            OC->>OC: HandlePartialFill()
            OC->>REST: CreateLimitOrder("buy")
            alt Error dari Gate.io
                OC->>OC: handleOrderError()
            end
            OC->>PC: RecordTrade()
            OC->>SS: Save(state)

        else Harga turun sentuh buy grid
            WS-->>MC: order filled (buy)
            MC->>OC: ExecuteBuy()
            OC->>OC: HandlePartialFill()
            OC->>REST: CreateLimitOrder("sell")
            alt Error dari Gate.io
                OC->>OC: handleOrderError()
            end
            OC->>PC: RecordTrade()
            OC->>SS: Save(state)

        else Max Drawdown triggered
            MC->>RC: HandleMaxDrawdown()
            RC->>REST: CancelAllOrders()
            RC->>SS: Save(state)

        else Harga di luar range
            MC->>RC: PauseTrading()

        else Setiap 30 detik
            MC->>MC: periodicOrderSync()
            MC->>REST: GetOrder() per active order
        end

        PC->>PC: CalculatePnL()
    end

    Note over B: OS Signal (SIGINT/SIGTERM)
    B->>B: Shutdown()
    B->>REST: CancelAllOrders()
    B->>SS: Save(state)
    B->>WS: Close()
```

---

## Referensi API Gate.io

### REST API (`gateapi-go v7`)

| Kegunaan                      | Method                                               | Endpoint                     |
|-------------------------------|------------------------------------------------------|------------------------------|
| Info pair (precision, min)    | `SpotApi.GetCurrencyPair(ctx, pair)`                 | `GET /spot/currency_pairs/X` |
| Harga terakhir                | `SpotApi.ListTickers(ctx, opts)`                     | `GET /spot/tickers`          |
| Cek saldo                    | `SpotApi.ListSpotAccounts(ctx, opts)`                | `GET /spot/accounts`         |
| Fee rate                     | `SpotApi.GetFee(ctx, pair)`                          | `GET /spot/fee`              |
| Pasang order                 | `SpotApi.CreateOrder(ctx, order, opts)`               | `POST /spot/orders`          |
| Batch order (max 10)         | `SpotApi.CreateBatchOrders(ctx, orders)`              | `POST /spot/batch_orders`    |
| Cancel order                 | `SpotApi.CancelOrder(ctx, id, pair, opts)`            | `DELETE /spot/orders/{id}`   |
| Cancel semua                 | `SpotApi.CancelOrders(ctx, pair, opts)`              | `DELETE /spot/orders`        |
| Status order                 | `SpotApi.GetOrder(ctx, id, pair, opts)`               | `GET /spot/orders/{id}`      |
| Daftar open order            | `SpotApi.ListAllOpenOrders(ctx, opts)`               | `GET /spot/open_orders`      |
| Riwayat trade                | `SpotApi.ListMyTrades(ctx, pair, opts)`              | `GET /spot/my_trades`        |
| Candlestick (volatilitas)    | `SpotApi.ListCandlesticks(ctx, pair, opts)`          | `GET /spot/candlesticks`     |

### WebSocket (`gatews/go`)

| Kegunaan                      | Channel Constant                               |
|-------------------------------|-------------------------------------------------|
| Ticker real-time              | `gatews.ChannelSpotTicker` (`spot.tickers`)     |
| Best bid/ask                  | `gatews.ChannelSpotBookTicker` (`spot.book_ticker`) |
| Order update (fill/cancel)    | `gatews.ChannelSpotOrder` (`spot.orders`)       |
| User trade terjadi            | `gatews.ChannelSpotUserTrade` (`spot.usertrades`) |
| Balance berubah               | `gatews.ChannelSpotBalance` (`spot.balances`)   |
| Candlestick (volatilitas)     | `gatews.ChannelSpotCandleStick` (`spot.candlesticks`) |

### Model Penting dari SDK

| Struct SDK                    | Digunakan Untuk                                  |
|-------------------------------|--------------------------------------------------|
| `gateapi.Order`               | Request & response untuk spot order               |
| `gateapi.Ticker`              | Data harga terakhir, high/low 24h                |
| `gateapi.SpotAccount`         | Saldo available & locked per currency             |
| `gateapi.CurrencyPair`        | Info pair: precision, min amount, fee             |
| `gateapi.SpotFee`             | Fee rate untuk pair tertentu                      |
| `gateapi.Trade`               | Riwayat trade personal                            |
| `gateapi.BatchOrder`          | Response batch order (sukses/gagal per order)     |
| `gateapi.GateAPIError`        | Error terstruktur: Label, Message, Detail         |
| `gatews.SpotTickerMsg`        | WS ticker: last, bid, ask, volume                 |
| `gatews.SpotOrderMsg`         | WS order update: status, filled, left             |
| `gatews.SpotBalancesMsg`      | WS balance change: total, available, freeze       |
| `gatews.SpotBookTickerMsg`    | WS best bid/ask price & size                     |
| `gatews.SpotCandleUpdateMsg`  | WS candlestick: OHLCV data                       |

### Error Handling Gate.io

| Error Label              | HTTP Code | Aksi Bot                                    |
|--------------------------|-----------|---------------------------------------------|
| `BALANCE_NOT_ENOUGH`     | 400       | Kurangi amount, retry                       |
| `AMOUNT_TOO_SMALL`       | 400       | Skip level, log warning                     |
| `INVALID_PARAM_VALUE`    | 400       | Log error, jangan retry                     |
| `ORDER_NOT_FOUND`        | 404       | Sinkronisasi state grid                     |
| `ORDER_CLOSED`           | 400       | Sinkronisasi state grid                     |
| `TOO_MANY_REQUESTS`      | 429       | Exponential backoff, retry                  |
| `SERVER_ERROR`           | 500       | Retry setelah delay                         |

---

> **Catatan**: Dokumen ini adalah blueprint arsitektur yang telah diperbaiki
> berdasarkan deep cross-check terhadap Gate.io SDK (`gateapi-go` dan `gatews`).
> Semua gap kritis (precision, state persistence, error handling, WS fallback)
> telah diintegrasikan ke dalam desain.
