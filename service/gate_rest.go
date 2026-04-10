package service

import (
	"context"
	"fmt"

	"github.com/antihax/optional"
	gateapi "github.com/gateio/gateapi-go/v6"
	"github.com/shopspring/decimal"

	"flows/util"
)

type GateREST struct {
	client *gateapi.APIClient
	ctx    context.Context
}

func NewGateREST(apiKey, apiSecret string) *GateREST {
	cfg := gateapi.NewConfiguration()
	client := gateapi.NewAPIClient(cfg)
	ctx := context.WithValue(context.Background(),
		gateapi.ContextGateAPIV4,
		gateapi.GateAPIV4{
			Key:    apiKey,
			Secret: apiSecret,
		},
	)
	return &GateREST{
		client: client,
		ctx:    ctx,
	}
}

func (g *GateREST) GetTicker(pair string) (gateapi.Ticker, error) {
	tickers, _, err := g.client.SpotApi.ListTickers(g.ctx,
		&gateapi.ListTickersOpts{CurrencyPair: optional.NewString(pair)})
	if err != nil {
		return gateapi.Ticker{}, err
	}
	if len(tickers) == 0 {
		return gateapi.Ticker{}, fmt.Errorf("ticker tidak ditemukan untuk pair %s", pair)
	}
	return tickers[0], nil
}

func (g *GateREST) GetCurrencyPair(pair string) (gateapi.CurrencyPair, error) {
	cp, _, err := g.client.SpotApi.GetCurrencyPair(g.ctx, pair)
	if err != nil {
		return gateapi.CurrencyPair{}, err
	}
	return cp, nil
}

func (g *GateREST) GetBalance(currency string) ([]gateapi.SpotAccount, error) {
	accounts, _, err := g.client.SpotApi.ListSpotAccounts(g.ctx,
		&gateapi.ListSpotAccountsOpts{Currency: optional.NewString(currency)})
	if err != nil {
		return nil, err
	}
	return accounts, nil
}

func (g *GateREST) GetFee(pair string) (gateapi.SpotFee, error) {
	fee, _, err := g.client.SpotApi.GetFee(g.ctx,
		&gateapi.GetFeeOpts{CurrencyPair: optional.NewString(pair)})
	if err != nil {
		return gateapi.SpotFee{}, err
	}
	return fee, nil
}

func (g *GateREST) CreateLimitOrder(pair, side string, amount, price decimal.Decimal) (gateapi.Order, error) {
	order := gateapi.Order{
		Text:         fmt.Sprintf("t-grid-%s-%s", side, price.String()),
		CurrencyPair: pair,
		Type:         "limit",
		Account:      "spot",
		Side:         side,
		Amount:       amount.String(),
		Price:        price.String(),
		TimeInForce:  "gtc",
	}

	var result gateapi.Order
	err := util.RetryWithBackoff(util.DefaultRetryConfig(), func() error {
		var apiErr error
		result, _, apiErr = g.client.SpotApi.CreateOrder(g.ctx, order, nil)
		return apiErr
	})

	return result, err
}

func (g *GateREST) CreateMarketOrder(pair, side string, amount decimal.Decimal) (gateapi.Order, error) {
	order := gateapi.Order{
		Text:         "t-grid-market",
		CurrencyPair: pair,
		Type:         "market",
		Account:      "spot",
		Side:         side,
		Amount:       amount.String(),
		TimeInForce:  "ioc",
	}

	result, _, err := g.client.SpotApi.CreateOrder(g.ctx, order, nil)
	return result, err
}

func (g *GateREST) CreateBatchOrders(orders []gateapi.Order) ([]gateapi.BatchOrder, error) {
	var result []gateapi.BatchOrder
	err := util.RetryWithBackoff(util.DefaultRetryConfig(), func() error {
		var apiErr error
		result, _, apiErr = g.client.SpotApi.CreateBatchOrders(g.ctx, orders, nil)
		return apiErr
	})
	return result, err
}

func (g *GateREST) CancelOrder(orderID, pair string) (gateapi.Order, error) {
	result, _, err := g.client.SpotApi.CancelOrder(g.ctx, orderID, pair, nil)
	return result, err
}

func (g *GateREST) CancelAllOrders(pair string) ([]gateapi.OrderCancel, error) {
	opts := &gateapi.CancelOrdersOpts{
		CurrencyPair: optional.NewString(pair),
	}
	result, _, err := g.client.SpotApi.CancelOrders(g.ctx, opts)
	return result, err
}

func (g *GateREST) GetOrder(orderID, pair string) (gateapi.Order, error) {
	result, _, err := g.client.SpotApi.GetOrder(g.ctx, orderID, pair, nil)
	return result, err
}

func (g *GateREST) ListOpenOrders(pair string) ([]gateapi.OpenOrders, error) {
	result, _, err := g.client.SpotApi.ListAllOpenOrders(g.ctx, nil)
	if err != nil {
		return nil, err
	}
	if pair == "" {
		return result, nil
	}
	var filtered []gateapi.OpenOrders
	for _, o := range result {
		if o.CurrencyPair == pair {
			filtered = append(filtered, o)
		}
	}
	return filtered, nil
}

func (g *GateREST) GetMyTrades(pair string) ([]gateapi.Trade, error) {
	opts := &gateapi.ListMyTradesOpts{
		CurrencyPair: optional.NewString(pair),
	}
	result, _, err := g.client.SpotApi.ListMyTrades(g.ctx, opts)
	return result, err
}

func (g *GateREST) ListCandlesticks(pair, interval string, limit int) ([][]string, error) {
	opts := &gateapi.ListCandlesticksOpts{
		Limit:    optional.NewInt32(int32(limit)),
		Interval: optional.NewString(interval),
	}
	result, _, err := g.client.SpotApi.ListCandlesticks(g.ctx, pair, opts)
	return result, err
}
