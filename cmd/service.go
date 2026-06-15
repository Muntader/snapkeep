package cmd

import (
	"fmt"
	"os"
	"github.com/Muntader/snapkeep/internal/config"
	"github.com/Muntader/snapkeep/internal/service"

	"github.com/spf13/cobra"
)

var serviceCmd = &cobra.Command{
	Use:   "service",
	Short: "Manage systemd service",
}

var serviceInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Install snapkeep as a systemd user service",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		binaryPath, err := os.Executable()
		if err != nil {
			return fmt.Errorf("get binary path: %w", err)
		}

		if err := service.Install(cfg.HomeDir, binaryPath); err != nil {
			return fmt.Errorf("install service: %w", err)
		}

		fmt.Println("Service installed. Run 'snapkeep service start' to start it.")
		fmt.Printf("Unit: ~/.config/systemd/user/snapkeep.service\n")
		return nil
	},
}

var serviceStartCmd = &cobra.Command{
	Use:   "start",
	Short: "Start snapkeep service",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := service.Start(); err != nil {
			return fmt.Errorf("start service: %w", err)
		}
		fmt.Println("Service started")
		return nil
	},
}

var serviceStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop snapkeep service",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := service.Stop(); err != nil {
			return fmt.Errorf("stop service: %w", err)
		}
		fmt.Println("Service stopped")
		return nil
	},
}

var serviceStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show snapkeep service status",
	RunE: func(cmd *cobra.Command, args []string) error {
		out, err := service.Status()
		fmt.Print(out)
		return err
	},
}

func init() {
	serviceCmd.AddCommand(serviceInstallCmd)
	serviceCmd.AddCommand(serviceStartCmd)
	serviceCmd.AddCommand(serviceStopCmd)
	serviceCmd.AddCommand(serviceStatusCmd)
}
