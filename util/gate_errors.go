package util

import (
	"fmt"
	"strings"

	gateapi "github.com/gateio/gateapi-go/v6"
)

type ErrorAction string

const (
	ActionRetry     ErrorAction = "retry"
	ActionSkip      ErrorAction = "skip"
	ActionSync      ErrorAction = "sync"
	ActionFatal     ErrorAction = "fatal"
	ActionReduceQty ErrorAction = "reduce_qty"
)

func ClassifyGateError(err error) (string, ErrorAction) {
	if err == nil {
		return "", ""
	}

	gateErr, ok := err.(gateapi.GateAPIError)
	if !ok {
		return "", ActionRetry
	}

	switch gateErr.Label {
	case "BALANCE_NOT_ENOUGH":
		return gateErr.Label, ActionReduceQty
	case "AMOUNT_TOO_SMALL":
		return gateErr.Label, ActionSkip
	case "INVALID_PARAM_VALUE":
		return gateErr.Label, ActionFatal
	case "ORDER_NOT_FOUND":
		return gateErr.Label, ActionSync
	case "ORDER_CLOSED":
		return gateErr.Label, ActionSync
	case "TOO_MANY_REQUESTS":
		return gateErr.Label, ActionRetry
	case "SERVER_ERROR":
		return gateErr.Label, ActionRetry
	default:
		return gateErr.Label, ActionRetry
	}
}

func IsBalanceNotEnough(err error) bool {
	label, _ := ClassifyGateError(err)
	return label == "BALANCE_NOT_ENOUGH"
}

func IsAmountTooSmall(err error) bool {
	label, _ := ClassifyGateError(err)
	return label == "AMOUNT_TOO_SMALL"
}

func IsRateLimitError(err error) bool {
	label, _ := ClassifyGateError(err)
	return label == "TOO_MANY_REQUESTS"
}

func IsOrderNotFound(err error) bool {
	label, _ := ClassifyGateError(err)
	return label == "ORDER_NOT_FOUND"
}

func IsOrderClosed(err error) bool {
	label, _ := ClassifyGateError(err)
	return label == "ORDER_CLOSED"
}

func IsInvalidParam(err error) bool {
	label, _ := ClassifyGateError(err)
	return label == "INVALID_PARAM_VALUE"
}

func FormatGateError(err error) string {
	gateErr, ok := err.(gateapi.GateAPIError)
	if !ok {
		return err.Error()
	}
	msg := gateErr.GetMessage()
	if msg == "" {
		msg = gateErr.Error()
	}
	return fmt.Sprintf("[%s] %s", gateErr.Label, msg)
}

func IsRetryableError(err error) bool {
	if err == nil {
		return false
	}

	errStr := err.Error()
	if strings.Contains(errStr, "connection refused") ||
		strings.Contains(errStr, "timeout") ||
		strings.Contains(errStr, "EOF") {
		return true
	}

	_, action := ClassifyGateError(err)
	return action == ActionRetry
}
