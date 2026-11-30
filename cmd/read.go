package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// readCmd represents the read command
var readCmd = &cobra.Command{
	Use:   "read",
	Short: "Read and redact all environment variables",
	Long: `Read every key from the active source with values replaced by <redacted>.

The active source is the process environment by default. With -i/--input,
the given secret file is read instead. If that file does not exist, xenv
warns and falls back to the process environment.

The JSON output reports the active source in its "source" field: the
literal "environment", or the path of the file that was read.

Examples:
  xenv read --json                     # from the process environment
  xenv -i .env.production read --json  # from a secret file`,
	Run: func(cmd *cobra.Command, args []string) {
		manager, activeSource, err := newSourceManager()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}

		redacted := make(map[string]string)
		for key := range manager.All() {
			redacted[key] = "<redacted>"
		}

		if jsonOutput {
			printJSON(map[string]interface{}{
				"source": activeSource,
				"keys":   redacted,
			})
		} else {
			// Keep stdout parseable as KEY=<redacted> lines; the source
			// goes to stderr.
			fmt.Fprintf(os.Stderr, "source: %s\n", activeSource)
			for key, value := range redacted {
				fmt.Printf("%s=%s\n", key, value)
			}
		}
	},
}

func init() {
	rootCmd.AddCommand(readCmd)
}
