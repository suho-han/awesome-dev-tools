package schedule

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"strings"
)

type Linux struct{}

func (l *Linux) Enable(task Task, interval string, hour int) error {
	interval, err := validateScheduleTiming(interval, hour)
	if err != nil {
		return err
	}
	cfg, err := taskDetails(task)
	if err != nil {
		return err
	}

	binPath := resolveBinaryPath()

	home, err := homeDirPath()
	if err != nil {
		return fmt.Errorf("cannot determine home directory: %w", err)
	}
	logPath := linuxLogPath(home, cfg.LogFile)
	if err := os.MkdirAll(path.Dir(logPath), 0o755); err != nil {
		return fmt.Errorf("create log dir: %w", err)
	}

	cronExpr := cronExpression(interval, hour)
	command := shellQuote(cfg.Command)
	for _, arg := range cfg.Args {
		command += " " + shellQuote(arg)
	}
	cronEntry := fmt.Sprintf("%s %s %s >> %s 2>&1 %s", cronExpr, shellQuote(binPath), command, shellQuote(logPath), cronMarker(task))

	// The list→modify→write cycle must hold the lock end to end, or two
	// concurrent enables for different tasks can drop one entry.
	unlock, err := lockCrontab()
	if err != nil {
		return fmt.Errorf("lock crontab: %w", err)
	}
	defer unlock()

	out, err := linuxCrontabList()
	if err != nil && !isNoCrontabError(err) {
		// Any list failure other than "no crontab yet" must abort the
		// rewrite: proceeding would replace every existing entry with only
		// the oct line.
		return fmt.Errorf("list crontab: %w", err)
	}
	if err != nil {
		out = []byte{}
	}
	lines := strings.Split(string(out), "\n")

	var newLines []string
	for _, line := range lines {
		if line == "" || strings.Contains(line, cronMarker(task)) {
			continue
		}
		newLines = append(newLines, line)
	}
	newLines = append(newLines, cronEntry)

	newCrontab := strings.Join(newLines, "\n") + "\n"
	if err := linuxCrontabWrite(newCrontab); err != nil {
		return err
	}

	return nil
}

func (l *Linux) Disable(task Task) error {
	unlock, err := lockCrontab()
	if err != nil {
		return fmt.Errorf("lock crontab: %w", err)
	}
	defer unlock()

	out, err := linuxCrontabList()
	if isNoCrontabError(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("list crontab: %w", err)
	}

	lines := strings.Split(string(out), "\n")
	var newLines []string
	found := false
	for _, line := range lines {
		if strings.Contains(line, cronMarker(task)) {
			found = true
			continue
		}
		if line != "" {
			newLines = append(newLines, line)
		}
	}

	if !found {
		return nil
	}

	newCrontab := strings.Join(newLines, "\n") + "\n"
	if len(newLines) == 0 {
		err = linuxCrontabRemove()
	} else {
		err = linuxCrontabWrite(newCrontab)
	}
	if err != nil {
		return err
	}
	return verifyDisabled(l, task)
}

func (l *Linux) Status(task Task) (string, error) {
	out, err := linuxCrontabList()
	if err != nil && !isNoCrontabError(err) {
		return "", fmt.Errorf("list crontab: %w", err)
	}
	if strings.Contains(string(out), cronMarker(task)) {
		return "enabled", nil
	}
	return "disabled", nil
}

func linuxLogPath(home, logFile string) string {
	return path.Join(home, ".oct", "logs", logFile)
}

func cronExpression(interval string, hour int) string {
	switch interval {
	case WeeklyInterval:
		return fmt.Sprintf("0 %d * * 1", hour)
	case DailyInterval:
		return fmt.Sprintf("0 %d * * *", hour)
	case TwelveHourInterval:
		return "0 */12 * * *"
	case SixHourInterval:
		return "0 */6 * * *"
	case OneHourInterval:
		return "0 * * * *"
	default:
		return fmt.Sprintf("0 %d * * *", hour)
	}
}

func cronMarker(task Task) string {
	return fmt.Sprintf("# oct-managed:%s", task)
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

// isNoCrontabError reports whether err from `crontab -l` means the user has
// no crontab yet (exit 1 with a "no crontab" message on stderr).
func isNoCrontabError(err error) bool {
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 1 {
		return false
	}
	return strings.Contains(strings.ToLower(string(exitErr.Stderr)), "no crontab")
}
