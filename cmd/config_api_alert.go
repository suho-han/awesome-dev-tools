package cmd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/notify"
)

func buildConfigAlertSnapshot() configAlertSnapshot {
	alert := buildAlertConfigFromViper(viper.GetBool("usage_alert_enabled"))
	// Match alert evaluation's effective defaults: a config explicitly storing
	// 0 is treated as unset, and normalizeConfigAlertUpdate rejects 0, so a
	// raw snapshot would deadlock every menubar save until repaired by hand.
	threshold := alert.ThresholdPct
	if threshold <= 0 {
		threshold = notify.DefaultUsageAlertThresholdPercent
	}
	cooldown := alert.CooldownMinutes
	if cooldown <= 0 {
		cooldown = notify.DefaultUsageAlertCooldownMinutes
	}
	// Runtime evaluation inherits window thresholds from the global default
	// (thresholdFor: window -> default -> legacy percent). The Swift settings
	// payload always sends the complete alert object, so reporting the legacy
	// percent here would persist it as an explicit window override on save.
	effectiveDefault := configAlertThreshold(alert.GlobalThresholds, "default", threshold)
	quietUntil := ""
	if !alert.QuietUntil.IsZero() {
		quietUntil = alert.QuietUntil.Format(time.RFC3339)
	}
	return configAlertSnapshot{
		Enabled:          alert.Enabled,
		ThresholdPercent: threshold,
		CooldownMinutes:  cooldown,
		QuietUntil:       quietUntil,
		Thresholds: configAlertThresholds{
			Default:   effectiveDefault,
			FiveHours: configAlertThreshold(alert.GlobalThresholds, "5h", effectiveDefault),
			SevenDays: configAlertThreshold(alert.GlobalThresholds, "7d", effectiveDefault),
			Monthly:   configAlertThreshold(alert.GlobalThresholds, "1m", effectiveDefault),
		},
	}
}

func configAlertThreshold(thresholds map[string]float64, window string, fallback float64) float64 {
	if value, ok := thresholds[window]; ok && value > 0 {
		return value
	}
	return fallback
}

func normalizeConfigAlertUpdate(payload *configAlertUpdatePayload) (configAlertUpdate, error) {
	if payload == nil {
		return configAlertUpdate{}, nil
	}
	thresholdPercent, err := normalizeConfigAlertPercent("threshold_percent", payload.ThresholdPercent)
	if err != nil {
		return configAlertUpdate{}, err
	}
	if payload.CooldownMinutes != nil && *payload.CooldownMinutes <= 0 {
		return configAlertUpdate{}, fmt.Errorf("invalid cooldown_minutes %d: must be a positive integer", *payload.CooldownMinutes)
	}

	var quietUntil *string
	if payload.QuietUntil != nil {
		value := strings.TrimSpace(*payload.QuietUntil)
		if value != "" {
			if _, err := time.Parse(time.RFC3339, value); err != nil {
				return configAlertUpdate{}, fmt.Errorf("invalid quiet_until %q: must be RFC3339 or empty", value)
			}
		}
		quietUntil = &value
	}

	thresholds, err := normalizeConfigAlertThresholds(payload.Thresholds)
	if err != nil {
		return configAlertUpdate{}, err
	}
	return configAlertUpdate{
		Enabled:          payload.Enabled,
		ThresholdPercent: thresholdPercent,
		CooldownMinutes:  payload.CooldownMinutes,
		QuietUntil:       quietUntil,
		Thresholds:       thresholds,
	}, nil
}

func normalizeConfigAlertPercent(name string, value *float64) (*float64, error) {
	if value == nil {
		return nil, nil
	}
	parsed, err := parseAlertPercent(name, strconv.FormatFloat(*value, 'f', -1, 64))
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func normalizeConfigAlertThresholds(payload *configAlertThresholdPayload) (*configAlertThresholdUpdate, error) {
	if payload == nil {
		return nil, nil
	}
	defaultThreshold, err := normalizeConfigAlertPercent("thresholds.default", payload.Default)
	if err != nil {
		return nil, err
	}
	fiveHours, err := normalizeConfigAlertPercent("thresholds.5h", payload.FiveHours)
	if err != nil {
		return nil, err
	}
	sevenDays, err := normalizeConfigAlertPercent("thresholds.7d", payload.SevenDays)
	if err != nil {
		return nil, err
	}
	monthly, err := normalizeConfigAlertPercent("thresholds.1m", payload.Monthly)
	if err != nil {
		return nil, err
	}
	return &configAlertThresholdUpdate{
		Default:   defaultThreshold,
		FiveHours: fiveHours,
		SevenDays: sevenDays,
		Monthly:   monthly,
	}, nil
}

func applyConfigAlertUpdate(alert configAlertUpdate) {
	if alert.Enabled != nil {
		viper.Set("usage_alert_enabled", *alert.Enabled)
	}
	if alert.ThresholdPercent != nil {
		viper.Set("usage_alert_threshold_percent", *alert.ThresholdPercent)
	}
	if alert.CooldownMinutes != nil {
		viper.Set("usage_alert_cooldown_minutes", *alert.CooldownMinutes)
	}
	if alert.QuietUntil != nil {
		viper.Set("usage_alert_quiet_until", *alert.QuietUntil)
	}
	if alert.Thresholds == nil {
		return
	}
	if alert.Thresholds.Default != nil {
		viper.Set("usage_alert_thresholds.default", *alert.Thresholds.Default)
	}
	if alert.Thresholds.FiveHours != nil {
		viper.Set("usage_alert_thresholds.5h", *alert.Thresholds.FiveHours)
	}
	if alert.Thresholds.SevenDays != nil {
		viper.Set("usage_alert_thresholds.7d", *alert.Thresholds.SevenDays)
	}
	if alert.Thresholds.Monthly != nil {
		viper.Set("usage_alert_thresholds.1m", *alert.Thresholds.Monthly)
	}
}
