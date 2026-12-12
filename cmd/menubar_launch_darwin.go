//go:build darwin && cgo

package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func launchSwiftMenubarHelper(detached bool) (bool, error) {
	execPath, err := os.Executable()
	if err != nil {
		return false, err
	}
	workingDir, _ := os.Getwd()
	launch, searched := resolveMenubarHelperLaunch(menubarEnvironmentMap(), execPath, workingDir)
	if launch.Executable == "" {
		return false, nil
	}
	readyFile := ""
	if !detached {
		readyFile, err = newMenubarReadyFilePath()
		if err != nil {
			return true, err
		}
		defer os.Remove(readyFile)
	}

	if bundle := menubarHelperBundlePath(launch.Executable); bundle != "" {
		return true, openMenubarHelperBundle(bundle, execPath, readyFile, searched)
	}

	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return true, err
	}
	defer devNull.Close()

	cmd := exec.Command(launch.Executable, launch.Args...)
	cmd.Env = menubarLaunchEnvironment(os.Environ(), execPath, readyFile)
	cmd.Stdout = devNull
	cmd.Stderr = devNull
	cmd.Stdin = devNull
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return true, fmt.Errorf("swift menubar helper launch failed (%s): %w", strings.Join(searched, ", "), err)
	}
	if detached {
		return true, nil
	}
	processDone := make(chan error, 1)
	go func() {
		processDone <- cmd.Wait()
	}()
	if err := waitForMenubarReady(readyFile, processDone, 10*time.Second); err != nil {
		// The helper keeps running detached after a failed wait; kill it so
		// a retry cannot stack a second instance.
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return true, err
	}
	fmt.Println("oct menubar ready")
	return true, nil
}

// openMenubarHelperBundle launches the bundled helper through LaunchServices
// rather than as a child of this process. A direct child would be
// attributed to whatever app hosts the calling terminal, and macOS would
// file the status item under that app's "Allow in Menu Bar" entry (see
// menubar_bundle.go). `open` makes the helper its own responsible process.
// -n always starts a new instance (callers already resolved the single-
// instance policy, and --env only reaches a fresh launch); -g keeps focus
// where it is.
func openMenubarHelperBundle(bundle, octPath, readyFile string, searched []string) error {
	args := []string{"-n", "-g", bundle, "--env", "OCT_MENUBAR_OCT_PATH=" + octPath}
	if readyFile != "" {
		args = append(args, "--env", menubarReadyEnvKey+"="+readyFile)
	}
	if out, err := exec.Command("/usr/bin/open", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("swift menubar helper launch failed (%s): %v: %s", strings.Join(searched, ", "), err, strings.TrimSpace(string(out)))
	}
	if readyFile == "" {
		return nil
	}
	// Not our child, so there is no exit to watch: a helper that dies
	// before signalling ready surfaces as the timeout.
	if err := waitForMenubarReady(readyFile, nil, 10*time.Second); err != nil {
		return err
	}
	fmt.Println("oct menubar ready")
	return nil
}
