package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const unitName = "snapkeep"

func unitPath(homeDir string) string {
	return filepath.Join(homeDir, ".config", "systemd", "user", unitName+".service")
}

func Install(homeDir, binaryPath string) error {
	unitDir := filepath.Dir(unitPath(homeDir))
	if err := os.MkdirAll(unitDir, 0o755); err != nil {
		return fmt.Errorf("create systemd user dir: %w", err)
	}

	// No SNAPKEEP_HOME here user systemd services already have the correct $HOME.
	// Setting SNAPKEEP_HOME incorrectly like .snapkeep breaks config paths.
	content := fmt.Sprintf(`[Unit]
Description=Snapkeep project backup daemon
Documentation=https://github.com/muntader/snapkeep
After=network-online.target

[Service]
Type=simple
ExecStart=%s daemon
Restart=always
RestartSec=10
UnsetEnvironment=SNAPKEEP_HOME

[Install]
WantedBy=default.target
`, binaryPath)

	if err := os.WriteFile(unitPath(homeDir), []byte(content), 0o644); err != nil {
		return fmt.Errorf("write unit file: %w", err)
	}

	if err := exec.Command("systemctl", "--user", "daemon-reload").Run(); err != nil {
		return fmt.Errorf("daemon-reload: %w", err)
	}

	return nil
}

func Uninstall(homeDir string) error {
	if err := exec.Command("systemctl", "--user", "stop", unitName).Run(); err != nil {
		// ignore if not running
	}
	if err := exec.Command("systemctl", "--user", "disable", unitName).Run(); err != nil {
		// ignore if not enabled
	}
	os.Remove(unitPath(homeDir))
	exec.Command("systemctl", "--user", "daemon-reload").Run()
	return nil
}

func Start() error {
	return exec.Command("systemctl", "--user", "start", unitName).Run()
}

func Stop() error {
	return exec.Command("systemctl", "--user", "stop", unitName).Run()
}

func Status() (string, error) {
	out, err := exec.Command("systemctl", "--user", "status", unitName).Output()
	if err != nil {
		return string(out), fmt.Errorf("status: %w", err)
	}
	return string(out), nil
}

func IsInstalled(homeDir string) bool {
	_, err := os.Stat(unitPath(homeDir))
	return err == nil
}
