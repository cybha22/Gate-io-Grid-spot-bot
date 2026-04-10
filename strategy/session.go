package strategy

import "time"

func GetCurrentSession(t time.Time) string {
	loc, _ := time.LoadLocation("Asia/Jakarta")
	wib := t.In(loc)
	hour := wib.Hour()

	switch {
	case hour >= 19 && hour < 22:
		return "overlap"
	case hour >= 4 && hour < 6:
		return "dead"
	case hour >= 6 && hour < 14:
		return "asia"
	case hour >= 14 && hour < 22:
		return "london"
	default:
		return "ny"
	}
}

func IsDeadZone(t time.Time) bool {
	return GetCurrentSession(t) == "dead"
}

func IsOverlapPeriod(t time.Time) bool {
	return GetCurrentSession(t) == "overlap"
}

func GetSessionCapitalMultiplier(session string) float64 {
	switch session {
	case "overlap":
		return 0.90
	case "ny":
		return 0.80
	case "london":
		return 0.70
	case "asia":
		return 0.50
	case "dead":
		return 0.20
	default:
		return 0.50
	}
}
