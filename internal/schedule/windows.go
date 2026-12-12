package schedule

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

type Windows struct {
	run func(...string) ([]byte, error)
}

func (w *Windows) runSchtasks(args ...string) ([]byte, error) {
	if w.run != nil {
		return w.run(args...)
	}
	cmd := exec.Command("schtasks", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && stderr.Len() > 0 {
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, err
}

func (w *Windows) Enable(task Task, interval string, hour int) error {
	interval, err := validateScheduleTiming(interval, hour)
	if err != nil {
		return err
	}
	cfg, err := taskDetails(task)
	if err != nil {
		return err
	}

	binPath := resolveBinaryPath()

	taskName := windowsTaskName(task)
	// /Create /F replaces the old task without a separate delete step.
	args := []string{"/Create", "/TN", taskName, "/TR", windowsTaskCommand(binPath, cfg.Command, cfg.Args...), "/SC", windowsScheduleType(interval)}
	if modifier := windowsScheduleModifier(interval); modifier != "" {
		args = append(args, "/MO", modifier)
	}
	if interval == WeeklyInterval {
		// Match the other platforms' fixed weekly day (macOS Weekday=1,
		// Linux cron's Monday): without /D, schtasks pins the task to the
		// weekday it was created on.
		args = append(args, "/D", "MON")
	}
	args = append(args, "/ST", windowsStartTime(interval, hour), "/F")
	if _, err := w.runSchtasks(args...); err != nil {
		return fmt.Errorf("create scheduled task %s: %w", taskName, err)
	}

	return nil
}

func (w *Windows) Disable(task Task) error {
	status, err := w.Status(task)
	if err != nil || status == "disabled" {
		return err
	}
	if _, err := w.runSchtasks("/Delete", "/TN", windowsTaskName(task), "/F"); err != nil {
		return fmt.Errorf("delete scheduled task: %w", err)
	}
	return verifyDisabled(w, task)
}

func (w *Windows) Status(task Task) (string, error) {
	// A single-task query has the same exit code for absence and failure.
	// Read task names from a successful listing without localized headers.
	out, err := w.runSchtasks("/Query", "/FO", "CSV", "/NH")
	if err != nil {
		return "", fmt.Errorf("query scheduled tasks: %w", err)
	}
	reader := csv.NewReader(bytes.NewReader(out))
	reader.FieldsPerRecord = -1
	for {
		row, err := reader.Read()
		if err == io.EOF {
			return "disabled", nil
		}
		if err != nil {
			return "", fmt.Errorf("parse scheduled tasks: %w", err)
		}
		if strings.EqualFold(strings.TrimPrefix(row[0], `\`), windowsTaskName(task)) {
			return "enabled", nil
		}
	}
}

func windowsScheduleType(interval string) string {
	switch interval {
	case WeeklyInterval:
		return "WEEKLY"
	case TwelveHourInterval, SixHourInterval, OneHourInterval:
		return "HOURLY"
	default:
		return "DAILY"
	}
}

func windowsScheduleModifier(interval string) string {
	switch interval {
	case TwelveHourInterval:
		return "12"
	case SixHourInterval:
		return "6"
	case OneHourInterval:
		return "1"
	default:
		return ""
	}
}

func windowsStartTime(interval string, hour int) string {
	if !IntervalUsesHour(interval) {
		return "00:00"
	}
	return fmt.Sprintf("%02d:00", hour)
}

func windowsTaskName(task Task) string {
	if task == SessionRefreshTask {
		return "OneClickToolsSessionRefresh"
	}
	return "OneClickToolsUpdate"
}

func windowsTaskCommand(binPath, command string, args ...string) string {
	return fmt.Sprintf("\"%s\" %s", binPath, strings.Join(append([]string{command}, args...), " "))
}
