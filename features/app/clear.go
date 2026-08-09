package app

import (
	"onyxide/shared"

	"github.com/spf13/cobra"
)

var force bool

func clearApps(c *cobra.Command, args []string) error {
	if !force {
		ok, err := shared.Confirm(c.InOrStdin(), c.OutOrStdout(),
			"Are you sure you want to clear all apps? y/N: ")
		if err != nil || !ok {
			return err
		}
	}

	return SaveApps([]App{})
}

var clearCmd = &cobra.Command{
	Use:   "clear",
	Short: "Clear apps",
	Long:  `Clear all apps from the system. This command will remove all app data and configurations.`,
	RunE:  clearApps,
}

func init() {
	clearCmd.Flags().BoolVarP(&force, "force", "y", false, "Clear without confirmation")
}
