package util

import (
	"fmt"
	"math"
	"time"
)

type RetryConfig struct {
	MaxRetries    int
	InitialDelay  time.Duration
	MaxDelay      time.Duration
	BackoffFactor float64
}

func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries:    3,
		InitialDelay:  500 * time.Millisecond,
		MaxDelay:      30 * time.Second,
		BackoffFactor: 2.0,
	}
}

func RetryWithBackoff(cfg RetryConfig, fn func() error) error {
	var lastErr error
	delay := cfg.InitialDelay

	for attempt := 0; attempt <= cfg.MaxRetries; attempt++ {
		lastErr = fn()
		if lastErr == nil {
			return nil
		}

		if !IsRetryableError(lastErr) {
			return lastErr
		}

		if attempt < cfg.MaxRetries {
			time.Sleep(delay)
			newDelay := time.Duration(float64(delay) * cfg.BackoffFactor)
			if newDelay > cfg.MaxDelay {
				newDelay = cfg.MaxDelay
			}
			delay = newDelay
		}
	}

	return fmt.Errorf("gagal setelah %d percobaan: %w", cfg.MaxRetries+1, lastErr)
}

func CalculateBackoff(attempt int, initialDelay time.Duration, maxDelay time.Duration) time.Duration {
	delay := time.Duration(float64(initialDelay) * math.Pow(2.0, float64(attempt)))
	if delay > maxDelay {
		delay = maxDelay
	}
	return delay
}
