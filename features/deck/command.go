package deck

import (
	"context"
	"errors"
	"fmt"
	"log"
	"onyxide/features/proj"
	"onyxide/store"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
)

const maxLogBytes = 1 << 20

var errNoConfig = errors.New("no deck config yet, create one with: onyxide deck init")

var (
	portFlag  string
	logFlag   string
	debugFlag bool
)

// Command runs the touchscreen deck and manages its config.
var Command = &cobra.Command{
	Use:   "deck",
	Short: "Run the CYD touchscreen deck",
	Long: `Connects to a Cheap Yellow Display over USB and shows your Onyxide projects
and custom buttons on it. Edit deck.json and the screen updates when you save.`,
	Args: cobra.NoArgs,
	RunE: runDeck,
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create a starter deck.json",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		path, err := writeSampleConfig()
		if err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "created %s\n", path)
		return nil
	},
}

var checkCmd = &cobra.Command{
	Use:   "check",
	Short: "Validate deck.json and print what the deck would show",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, err := loadConfigOrHint()
		if err != nil {
			return err
		}
		projects, err := proj.LoadProjects()
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), describeScreens(buildScreens(cfg, projects)))
		return nil
	},
}

var pathCmd = &cobra.Command{
	Use:   "path",
	Short: "Print the location of deck.json",
	Args:  cobra.NoArgs,
	Run: func(cmd *cobra.Command, _ []string) {
		fmt.Fprintln(cmd.OutOrStdout(), configPath())
	},
}

var iconsCmd = &cobra.Command{
	Use:   "icons",
	Short: "List the icons a button can use",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		builtin, custom, err := iconNames()
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		fmt.Fprintf(out, "Bundled:\n  %s\n\n", strings.Join(builtin, " "))
		fmt.Fprintf(out, "Your icons, from %s:\n  %s\n", iconsDir(), strings.Join(custom, " "))
		return nil
	},
}

var autostartCmd = &cobra.Command{
	Use:       "autostart [on|off]",
	Short:     "Start the deck when you log in",
	Args:      cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs),
	ValidArgs: []string{"on", "off"},
	RunE: func(cmd *cobra.Command, args []string) error {
		out := cmd.OutOrStdout()
		if len(args) == 1 && args[0] == "off" {
			if err := disableAutostart(); err != nil {
				return err
			}
			fmt.Fprintln(out, "autostart is off")
			return nil
		}
		if len(args) == 1 {
			command, err := enableAutostart()
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "autostart is on: %s\n", command)
			return nil
		}
		command, err := autostartStatus()
		if err != nil {
			return err
		}
		if command == "" {
			fmt.Fprintln(out, "autostart is off")
		} else {
			fmt.Fprintf(out, "autostart is on: %s\n", command)
		}
		return nil
	},
}

var updateCmd = &cobra.Command{
	Use:   "update <firmware.bin>",
	Short: "Install new firmware on the board over USB, without touching its buttons",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		out := cmd.OutOrStdout()
		cmd.SilenceUsage = true
		return updateFirmware(args[0], portFlag, func(format string, a ...any) {
			fmt.Fprintf(out, format, a...)
		})
	},
}

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Check that this system is set up for the deck",
	Args:  cobra.NoArgs,
	Run: func(cmd *cobra.Command, _ []string) {
		runDoctor(cmd.OutOrStdout())
	},
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show whether the deck is running, connected and locked",
	Args:  cobra.NoArgs,
	Run: func(cmd *cobra.Command, _ []string) {
		state, running := readRunningDeck()
		// Autostart is not available everywhere, which simply reads as off.
		autostart, _ := autostartStatus()
		fmt.Fprint(cmd.OutOrStdout(), formatStatus(state, running, autostart))
	},
}

var stopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the running deck",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		stopped, err := stopRunningDeck()
		if err != nil {
			return err
		}
		if stopped {
			fmt.Fprintln(cmd.OutOrStdout(), "the deck has stopped")
		} else {
			fmt.Fprintln(cmd.OutOrStdout(), "the deck was not running")
		}
		return nil
	},
}

func init() {
	Command.PersistentFlags().StringVar(&portFlag, "port", "", "serial port, e.g. COM4 (default: detect)")
	Command.Flags().StringVar(&logFlag, "log", "", "write the log to this file")
	Command.Flags().BoolVar(&debugFlag, "debug", false, "also log the details of every touch")
	Command.AddCommand(initCmd, checkCmd, pathCmd, iconsCmd, autostartCmd, updateCmd, doctorCmd, statusCmd, stopCmd)
}

func runDeck(cmd *cobra.Command, _ []string) error {
	// From here on, an error is about the deck, not about how it was called.
	cmd.SilenceUsage = true
	if logFlag != "" {
		if err := os.MkdirAll(filepath.Dir(logFlag), 0755); err != nil {
			return err
		}
		rotateLog(logFlag)
		f, err := os.OpenFile(logFlag, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		defer f.Close()
		log.SetOutput(f)
	}
	if warning := lockDetectionWarning(); warning != "" {
		log.Printf("warning: %s", warning)
	}
	if _, err := loadConfigOrHint(); errors.Is(err, errNoConfig) {
		return err
	}
	if err := claimDeck(); err != nil {
		return err
	}
	defer releaseDeck()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return serve(ctx, portFlag)
}

func loadConfigOrHint() (Config, error) {
	cfg, err := LoadConfig()
	if errors.Is(err, os.ErrNotExist) {
		return cfg, errNoConfig
	}
	return cfg, err
}

// defaultLogPath sits beside the data folder rather than in it, so writing to
// the log does not wake the file watcher.
func defaultLogPath() string {
	return filepath.Join(filepath.Dir(store.DataDir()), "deck.log")
}

// rotateLog stops a deck that runs for months from growing its log without limit.
func rotateLog(path string) {
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogBytes {
		_ = os.Rename(path, path+".old")
	}
}

func dirOf(path string) string {
	return filepath.Dir(path)
}
