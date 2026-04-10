package service

import (
	"encoding/json"
	"log"

	gatews "github.com/gateio/gatews/go"
)

type GateWS struct {
	ws *gatews.WsService
}

func NewGateWS(apiKey, apiSecret string) (*GateWS, error) {
	conf := gatews.NewConnConfFromOption(&gatews.ConfOptions{
		Key:              apiKey,
		Secret:           apiSecret,
		ShowReconnectMsg: true,
	})
	ws, err := gatews.NewWsService(nil, nil, conf)
	if err != nil {
		return nil, err
	}
	return &GateWS{ws: ws}, nil
}

func (g *GateWS) SubscribeTicker(pairs []string, callback func(string, string)) {
	g.ws.SetCallBack(gatews.ChannelSpotTicker, func(msg *gatews.UpdateMsg) {
		var ticker gatews.SpotTickerMsg
		if err := json.Unmarshal(msg.Result, &ticker); err != nil {
			log.Printf("error parsing ticker: %v", err)
			return
		}
		callback(ticker.CurrencyPair, ticker.Last)
	})
	g.ws.Subscribe(gatews.ChannelSpotTicker, pairs)
}

func (g *GateWS) SubscribeOrderUpdate(pairs []string, callback func([]gatews.SpotOrderMsg)) {
	g.ws.SetCallBack(gatews.ChannelSpotOrder, func(msg *gatews.UpdateMsg) {
		var orders []gatews.SpotOrderMsg
		if err := json.Unmarshal(msg.Result, &orders); err != nil {
			var single gatews.SpotOrderMsg
			if err2 := json.Unmarshal(msg.Result, &single); err2 != nil {
				log.Printf("error parsing order update: %v", err)
				return
			}
			orders = []gatews.SpotOrderMsg{single}
		}
		callback(orders)
	})
	g.ws.Subscribe(gatews.ChannelSpotOrder, pairs)
}

func (g *GateWS) SubscribeUserTrades(pairs []string, callback func([]gatews.SpotUserTradesMsg)) {
	g.ws.SetCallBack(gatews.ChannelSpotUserTrade, func(msg *gatews.UpdateMsg) {
		var trades []gatews.SpotUserTradesMsg
		if err := json.Unmarshal(msg.Result, &trades); err != nil {
			var single gatews.SpotUserTradesMsg
			if err2 := json.Unmarshal(msg.Result, &single); err2 != nil {
				log.Printf("error parsing user trades: %v", err)
				return
			}
			trades = []gatews.SpotUserTradesMsg{single}
		}
		callback(trades)
	})
	g.ws.Subscribe(gatews.ChannelSpotUserTrade, pairs)
}

func (g *GateWS) SubscribeBalance(callback func([]gatews.SpotBalancesMsg)) {
	g.ws.SetCallBack(gatews.ChannelSpotBalance, func(msg *gatews.UpdateMsg) {
		var balances []gatews.SpotBalancesMsg
		if err := json.Unmarshal(msg.Result, &balances); err != nil {
			var single gatews.SpotBalancesMsg
			if err2 := json.Unmarshal(msg.Result, &single); err2 != nil {
				log.Printf("error parsing balances: %v", err)
				return
			}
			balances = []gatews.SpotBalancesMsg{single}
		}
		callback(balances)
	})
	g.ws.Subscribe(gatews.ChannelSpotBalance, nil)
}

func (g *GateWS) SubscribeBookTicker(pairs []string, callback func(gatews.SpotBookTickerMsg)) {
	g.ws.SetCallBack(gatews.ChannelSpotBookTicker, func(msg *gatews.UpdateMsg) {
		var bt gatews.SpotBookTickerMsg
		if err := json.Unmarshal(msg.Result, &bt); err != nil {
			log.Printf("error parsing book ticker: %v", err)
			return
		}
		callback(bt)
	})
	g.ws.Subscribe(gatews.ChannelSpotBookTicker, pairs)
}

func (g *GateWS) Close() {
	if g.ws != nil && g.ws.GetConnection() != nil {
		g.ws.GetConnection().Close()
	}
}
