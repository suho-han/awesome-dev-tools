package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/schedule"
	"github.com/suho-han/one-click-ai-tools/internal/update"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

type configToolStatus struct {
	Name       string `json:"name"`
	BinaryName string `json:"binary_name"`
	Enabled    bool   `json:"enabled"`
	CanUpdate  bool   `json:"can_update"`
	// Installed version, filled only by snapshots that probed for it
	// (`config list --json --probe-versions`); empty means not installed.
	Version string `json:"version,omitempty"`
}

// configScheduleSnapshot reports the platform scheduler's persisted state for
// one oct-managed task. Interval is empty when the task is disabled or the
// interval cannot be recovered from the platform (hand-edited schedules,
// Windows schtasks); Hour is only meaningful for weekly/daily.
type configScheduleSnapshot struct {
	Enabled  bool   `json:"enabled"`
	Interval string `json:"interval"`
	Hour     int    `json:"hour"`
}

type configSnapshot struct {
	ConfigFile             string                 `json:"config_file"`
	MenubarTitleMode       string                 `json:"menubar_title_mode"`
	MenubarRefreshInterval string                 `json:"menubar_refresh_interval"`
	SessionRefreshEnabled  bool                   `json:"session_refresh_enabled"`
	SessionRefreshInterval string                 `json:"session_refresh_interval"`
	SessionRefreshHour     int                    `json:"session_refresh_hour"`
	TelemetryEnabled       bool                   `json:"telemetry_enabled"`
	AgentUpdateSchedule    configScheduleSnapshot `json:"agent_update_schedule"`
	AgentOrder             []string               `json:"agent_order"`
	Tools                  []configToolStatus     `json:"tools"`
	Alert                  configAlertSnapshot    `json:"alert"`
}

type configAlertSnapshot struct {
	Enabled          bool                  `json:"enabled"`
	ThresholdPercent float64               `json:"threshold_percent"`
	CooldownMinutes  int                   `json:"cooldown_minutes"`
	QuietUntil       string                `json:"quiet_until"`
	Thresholds       configAlertThresholds `json:"thresholds"`
}

type configAlertThresholds struct {
	Default   float64 `json:"default"`
	FiveHours float64 `json:"5h"`
	SevenDays float64 `json:"7d"`
	Monthly   float64 `json:"1m"`
}

// configScheduleUpdatePayload carries the settings UI's desired agent-update
// schedule. A nil payload leaves the platform scheduler untouched.
type configScheduleUpdatePayload struct {
	Enabled  *bool  `json:"enabled"`
	Interval string `json:"interval"`
	Hour     *int   `json:"hour"`
}

type configUpdatePayload struct {
	EnabledTools           []string                     `json:"enabled_tools"`
	MenubarTitleMode       string                       `json:"menubar_title_mode"`
	SessionRefreshEnabled  *bool                        `json:"session_refresh_enabled"`
	SessionRefreshInterval string                       `json:"session_refresh_interval"`
	SessionRefreshHour     *int                         `json:"session_refresh_hour"`
	TelemetryEnabled       *bool                        `json:"telemetry_enabled"`
	AgentUpdateSchedule    *configScheduleUpdatePayload `json:"agent_update_schedule"`
	AgentOrder             []string                     `json:"agent_order"`
	Alert                  *configAlertUpdatePayload    `json:"alert"`
}

type configAlertUpdatePayload struct {
	Enabled          *bool                        `json:"enabled"`
	ThresholdPercent *float64                     `json:"threshold_percent"`
	CooldownMinutes  *int                         `json:"cooldown_minutes"`
	QuietUntil       *string                      `json:"quiet_until"`
	Thresholds       *configAlertThresholdPayload `json:"thresholds"`
}

type configAlertThresholdPayload struct {
	Default   *float64 `json:"default"`
	FiveHours *float64 `json:"5h"`
	SevenDays *float64 `json:"7d"`
	Monthly   *float64 `json:"1m"`
}

type configAlertUpdate struct {
	Enabled          *bool
	ThresholdPercent *float64
	CooldownMinutes  *int
	QuietUntil       *string
	Thresholds       *configAlertThresholdUpdate
}

type configAlertThresholdUpdate struct {
	Default   *float64
	FiveHours *float64
	SevenDays *float64
	Monthly   *float64
}

func parseConfigUpdatePayload(raw string) (configUpdatePayload, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return configUpdatePayload{}, fmt.Errorf("missing --payload payload")
	}
	var payload configUpdatePayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return configUpdatePayload{}, fmt.Errorf("invalid config update json: %w", err)
	}
	return payload, nil
}

// snapshotToolOrder resolves the agent_order and enabled_tools config values
// into the snapshot's ordered entries. agent_order entries come first (raw
// values may carry several comma-joined names), then the whole catalog when
// enabled_tools is unset, then any enabled_tools entry agent_order missed.
// A settings save round-trips this list, so a dropped entry would silently
// shrink the effective enabled set — every source must surface.
func snapshotToolOrder(rawOrder, enabledTools []string) (agentOrder []string, tools []configToolStatus) {
	orderedTools := update.GetOrderedTools(rawOrder)
	toolByBinary := make(map[string]update.Tool, len(orderedTools))
	for _, tool := range orderedTools {
		toolByBinary[tool.BinaryName] = tool
	}

	order := make([]string, 0, len(orderedTools))
	statuses := make([]configToolStatus, 0, len(orderedTools))
	seen := map[string]bool{}
	appendTool := func(tool update.Tool) {
		if seen[tool.BinaryName] {
			return
		}
		seen[tool.BinaryName] = true
		order = append(order, tool.BinaryName)
		statuses = append(statuses, configToolStatus{
			Name:       tool.Name,
			BinaryName: tool.BinaryName,
			Enabled:    configToolEnabled(enabledTools, tool),
			CanUpdate:  true,
		})
	}
	appendStandalone := func(p usage.Provider) {
		if seen[p.Name] {
			return
		}
		seen[p.Name] = true
		order = append(order, p.Name)
		statuses = append(statuses, configToolStatus{
			Name:       p.Name,
			BinaryName: p.Name,
			Enabled:    standaloneProviderEnabled(enabledTools, rawOrder, p),
		})
	}
	lookup := func(part string) {
		if p, ok := usage.LookupStandalone(part); ok {
			appendStandalone(p)
			return
		}
		if tool, ok := toolByBinary[update.NormalizeToolName(part)]; ok {
			appendTool(tool)
		}
	}

	// Walk the requested order first so installable tools and standalone
	// usage providers appear exactly where the user put them.
	for _, part := range splitConfigEntries(rawOrder) {
		lookup(part)
	}
	// An unset enabled_tools means "every installable tool", so the whole
	// catalog must surface.
	if len(enabledTools) == 0 {
		for _, tool := range orderedTools {
			appendTool(tool)
		}
	}
	for _, part := range splitConfigEntries(enabledTools) {
		lookup(part)
	}
	return order, statuses
}

func buildConfigSnapshot(configFile string) (configSnapshot, error) {
	agentUpdateSchedule, err := buildAgentUpdateScheduleSnapshot()
	if err != nil {
		return configSnapshot{}, err
	}
	agentOrder, tools := snapshotToolOrder(viper.GetStringSlice("agent_order"), viper.GetStringSlice("enabled_tools"))

	return configSnapshot{
		ConfigFile:             configFile,
		MenubarTitleMode:       normalizedMenubarTitleMode(viper.GetString("menubar_title_mode")),
		MenubarRefreshInterval: normalizedMenubarRefreshInterval(viper.GetString("menubar_refresh_interval")),
		SessionRefreshEnabled:  viper.GetBool("session_refresh_enabled"),
		SessionRefreshInterval: normalizedConfigRefreshInterval(viper.GetString("session_refresh_interval")),
		SessionRefreshHour:     normalizedConfigRefreshHour(viper.GetInt("session_refresh_hour")),
		TelemetryEnabled:       viper.GetBool("telemetry_enabled"),
		AgentUpdateSchedule:    agentUpdateSchedule,
		AgentOrder:             agentOrder,
		Tools:                  tools,
		Alert:                  buildConfigAlertSnapshot(),
	}, nil
}

// configScheduleScheduler is the scheduler source for the config API's
// agent-update schedule surface; a var so tests can stub the platform
// scheduler.
var configScheduleScheduler = schedule.GetScheduler

// buildAgentUpdateScheduleSnapshot reads back the persisted agent-update
// schedule straight from the platform scheduler (launchd plist / crontab /
// schtasks). If inspection fails, no settings snapshot can safely be saved:
// reporting "off" would turn an unrelated settings save into a disable.
func buildAgentUpdateScheduleSnapshot() (configScheduleSnapshot, error) {
	scheduler, err := configScheduleScheduler()
	if err != nil {
		return configScheduleSnapshot{}, fmt.Errorf("scheduler unavailable: %w", err)
	}
	state, err := scheduler.Describe(schedule.AgentUpdateTask)
	if err != nil {
		return configScheduleSnapshot{}, fmt.Errorf("failed to read the current agent-update schedule: %w", err)
	}
	hour := state.Hour
	if !state.Enabled {
		// Report the effective default the next enable would use, so the
		// settings UI's hour control starts somewhere sensible instead of at
		// midnight just because the schedule is off.
		hour = schedule.DefaultHour
	}
	return configScheduleSnapshot{Enabled: state.Enabled, Interval: state.Interval, Hour: hour}, nil
}

// applyConfigUpdateAndSave restores the platform schedule when config
// persistence fails. The scheduler is a separate store, so a failed save
// must not leave an apparently rejected automatic update enabled.
func applyConfigUpdateAndSave(payload configUpdatePayload) error {
	var scheduler schedule.Scheduler
	var previous schedule.CurrentSchedule
	if desired := payload.AgentUpdateSchedule; desired != nil {
		var err error
		scheduler, err = configScheduleScheduler()
		if err != nil {
			return fmt.Errorf("scheduler unavailable: %w", err)
		}
		previous, err = scheduler.Describe(schedule.AgentUpdateTask)
		if err != nil {
			return fmt.Errorf("failed to read the current agent-update schedule: %w", err)
		}
		if previous.Enabled && previous.Interval == "" &&
			(desired.Enabled == nil || !*desired.Enabled || strings.TrimSpace(desired.Interval) != "") {
			return fmt.Errorf("cannot change an agent-update schedule with an unknown interval through config update")
		}
	}
	if err := applyConfigUpdate(payload); err != nil {
		return err
	}
	if err := writeConfig(); err != nil {
		saveErr := fmt.Errorf("failed to write config: %w", err)
		if scheduler == nil {
			return saveErr
		}
		after, inspectErr := scheduler.Describe(schedule.AgentUpdateTask)
		if inspectErr == nil && after == previous {
			return saveErr
		}
		var restoreErr error
		if previous.Enabled {
			restoreErr = scheduler.Enable(schedule.AgentUpdateTask, previous.Interval, previous.Hour)
		} else {
			restoreErr = scheduler.Disable(schedule.AgentUpdateTask)
		}
		if restoreErr != nil {
			return errors.Join(saveErr, fmt.Errorf("failed to restore previous agent-update schedule: %w", restoreErr))
		}
		return saveErr
	}
	return nil
}

func applyConfigUpdate(payload configUpdatePayload) error {
	normalizedTools, shouldSetTools, err := normalizeConfigUpdateTools(payload.EnabledTools)
	if err != nil {
		return err
	}
	titleMode, shouldSetTitleMode, err := normalizeConfigUpdateMenubarTitleMode(payload.MenubarTitleMode)
	if err != nil {
		return err
	}
	interval, shouldSetInterval, err := normalizeConfigUpdateInterval(payload.SessionRefreshInterval)
	if err != nil {
		return err
	}
	hour, shouldSetHour, err := normalizeConfigUpdateHour(payload.SessionRefreshHour)
	if err != nil {
		return err
	}
	agentOrder, shouldSetOrder, err := normalizeConfigUpdateOrder(payload.AgentOrder)
	if err != nil {
		return err
	}
	alert, err := normalizeConfigAlertUpdate(payload.Alert)
	if err != nil {
		return err
	}

	if shouldSetTools {
		viper.Set("enabled_tools", normalizedTools)
	}
	if shouldSetOrder {
		viper.Set("agent_order", agentOrder)
	}
	if shouldSetTitleMode {
		viper.Set("menubar_title_mode", titleMode)
	}
	if payload.SessionRefreshEnabled != nil {
		viper.Set("session_refresh_enabled", *payload.SessionRefreshEnabled)
	}
	if payload.TelemetryEnabled != nil {
		viper.Set("telemetry_enabled", *payload.TelemetryEnabled)
	}
	if shouldSetInterval {
		viper.Set("session_refresh_interval", interval)
	}
	if shouldSetHour {
		viper.Set("session_refresh_hour", hour)
	}
	applyConfigAlertUpdate(alert)
	return applyAgentUpdateScheduleUpdate(payload.AgentUpdateSchedule)
}

// applyAgentUpdateScheduleUpdate syncs the platform scheduler with the
// payload's desired agent-update schedule. The settings UI sends the full
// payload on every save, so an update matching the persisted scheduler state
// is skipped — only a real change runs Enable/Disable (rewriting the launchd
// plist or crontab). An enabled payload with no usable interval is the
// round-trip of an "enabled, interval unknown" state: it passes only when the
// current state matches, never guesses an interval.
func applyAgentUpdateScheduleUpdate(payload *configScheduleUpdatePayload) error {
	if payload == nil {
		return nil
	}
	enabled := payload.Enabled != nil && *payload.Enabled
	scheduler, err := configScheduleScheduler()
	if err != nil {
		return fmt.Errorf("scheduler unavailable: %w", err)
	}
	current, err := scheduler.Describe(schedule.AgentUpdateTask)
	if err != nil {
		return fmt.Errorf("failed to read the current agent-update schedule: %w", err)
	}

	hour := schedule.DefaultHour
	if payload.Hour != nil {
		if *payload.Hour < 0 || *payload.Hour > 23 {
			return fmt.Errorf("invalid agent_update_schedule hour %d (must be 0-23)", *payload.Hour)
		}
		hour = *payload.Hour
	}
	if !enabled {
		if !current.Enabled {
			return nil
		}
		if err := scheduler.Disable(schedule.AgentUpdateTask); err != nil {
			return fmt.Errorf("failed to disable the agent-update schedule: %w", err)
		}
		return nil
	}

	interval := strings.TrimSpace(payload.Interval)
	parsed, err := schedule.ParseInterval(interval)
	if err != nil {
		if interval == "" && current.Enabled {
			return nil
		}
		return fmt.Errorf("invalid agent_update_schedule interval: %w", err)
	}
	if current.Enabled && current.Interval == parsed &&
		(!schedule.IntervalUsesHour(parsed) || current.Hour == hour) {
		return nil
	}
	if err := scheduler.Enable(schedule.AgentUpdateTask, parsed, hour); err != nil {
		return fmt.Errorf("failed to enable the agent-update schedule: %w", err)
	}
	return nil
}

func configToolEnabled(enabledTools []string, tool update.Tool) bool {
	if len(enabledTools) == 0 {
		return true
	}
	// Comma-joined entries are legal config values (GetStringSlice keeps
	// them intact) and every other consumer splits them, so a snapshot
	// flag must not disagree with what usage actually fetches.
	for _, part := range splitConfigEntries(enabledTools) {
		if tool.MatchesName(part) {
			return true
		}
	}
	return false
}

func normalizeConfigUpdateTools(rawTools []string) ([]string, bool, error) {
	if rawTools == nil {
		return nil, false, nil
	}
	if len(rawTools) == 0 {
		return nil, false, fmt.Errorf("enabled_tools must include at least one provider")
	}
	normalized := make([]string, 0, len(rawTools))
	seen := map[string]bool{}
	for _, rawTool := range rawTools {
		name, ok := canonicalConfigProvider(rawTool)
		if !ok {
			return nil, false, fmt.Errorf("unknown provider: %s", rawTool)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		normalized = append(normalized, name)
	}
	return normalized, true, nil
}

// normalizeConfigUpdateOrder validates and canonicalizes the order sent by a
// settings save. It deliberately does not pad the list with catalog
// defaults: the snapshot mirrors the config file, so the save must write
// back exactly what the UI showed the user.
func normalizeConfigUpdateOrder(rawOrder []string) ([]string, bool, error) {
	if rawOrder == nil {
		return nil, false, nil
	}
	if len(rawOrder) == 0 {
		return nil, false, fmt.Errorf("agent_order must include at least one provider")
	}

	normalized := make([]string, 0, len(rawOrder))
	seen := map[string]bool{}
	for _, rawTool := range rawOrder {
		name, ok := canonicalConfigProvider(rawTool)
		if !ok {
			return nil, false, fmt.Errorf("unknown provider in agent_order: %s", rawTool)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		normalized = append(normalized, name)
	}
	return normalized, true, nil
}

func normalizeConfigUpdateMenubarTitleMode(rawMode string) (string, bool, error) {
	rawMode = strings.TrimSpace(strings.ToLower(rawMode))
	if rawMode == "" {
		return "", false, nil
	}
	if rawMode != "oct" && rawMode != "compact" {
		return "", false, fmt.Errorf("invalid menubar_title_mode %q (use oct or compact)", rawMode)
	}
	return rawMode, true, nil
}

func normalizeConfigUpdateInterval(rawInterval string) (string, bool, error) {
	rawInterval = strings.TrimSpace(rawInterval)
	if rawInterval == "" {
		return "", false, nil
	}
	interval, err := schedule.ParseInterval(rawInterval)
	if err != nil {
		return "", false, err
	}
	return interval, true, nil
}

func normalizeConfigUpdateHour(rawHour *int) (int, bool, error) {
	if rawHour == nil {
		return 0, false, nil
	}
	if *rawHour < 0 || *rawHour > 23 {
		return 0, false, fmt.Errorf("invalid session_refresh_hour %d (must be 0-23)", *rawHour)
	}
	return *rawHour, true, nil
}

func normalizedMenubarTitleMode(rawMode string) string {
	rawMode = strings.TrimSpace(strings.ToLower(rawMode))
	if rawMode != "oct" && rawMode != "compact" {
		return "oct"
	}
	return rawMode
}

// normalizedMenubarRefreshInterval mirrors the Go menubar's own parser
// (menubarRefreshInterval): Go-duration strings, defaulting to "1m" when
// empty or invalid, so the Swift app receives exactly what the legacy
// menubar would act on.
func normalizedMenubarRefreshInterval(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "1m"
	}
	if _, err := time.ParseDuration(raw); err != nil {
		return "1m"
	}
	return raw
}

func normalizedConfigRefreshInterval(rawInterval string) string {
	interval, err := schedule.ParseInterval(rawInterval)
	if err != nil {
		return "daily"
	}
	return interval
}

func normalizedConfigRefreshHour(rawHour int) int {
	if rawHour < 0 || rawHour > 23 {
		return 9
	}
	return rawHour
}

func canonicalConfigTool(rawTool string) (update.Tool, bool) {
	for _, tool := range update.Tools {
		if tool.MatchesName(rawTool) {
			return tool, true
		}
	}
	return update.Tool{}, false
}

// canonicalConfigProvider resolves a raw config entry to its canonical config
// value, accepting both installable tools and standalone usage providers.
func canonicalConfigProvider(rawTool string) (string, bool) {
	if tool, ok := canonicalConfigTool(rawTool); ok {
		return tool.BinaryName, true
	}
	if p, ok := usage.LookupStandalone(rawTool); ok {
		return p.Name, true
	}
	return "", false
}

// standaloneProviderEnabled follows usage's opt-in authority: when
// enabled_tools is empty, agent_order opts standalone providers in.
func standaloneProviderEnabled(enabledTools, agentOrder []string, p usage.Provider) bool {
	if len(enabledTools) == 0 {
		enabledTools = agentOrder
	}
	for _, part := range splitConfigEntries(enabledTools) {
		if resolved, ok := usage.LookupStandalone(part); ok && resolved.Name == p.Name {
			return true
		}
	}
	return false
}

func configPathForDisplay() string {
	if used := viper.ConfigFileUsed(); used != "" {
		return used
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "$HOME/.oct/config.yaml"
	}
	return filepath.Join(home, ".oct", "config.yaml")
}
