package proj

import (
	"onyxide/shared"

	"github.com/spf13/cobra"
)

var force bool

func clearProjects(c *cobra.Command, args []string) error {
	if !force {
		ok, err := shared.Confirm(c.InOrStdin(), c.OutOrStdout(),
			"Are you sure you want to clear all projects? y/N: ")
		if err != nil || !ok {
			return err
		}
	}
	return SaveProjects([]Project{})
}

var clearCmd = &cobra.Command{
	Use:   "clear",
	Short: "Clear projects",
	Long:  `Clear all projects from the system. This command will remove all projects data and configurations.`,
	RunE:  clearProjects,
}

func init() {
	clearCmd.Flags().BoolVarP(&force, "force", "y", false, "Clear without confirmation")
}
