package cmd

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

var (
	syncTargetFlag  string
	syncAppID       string
	syncGroup       string
	syncTokenKey    string
	syncAPIURL      string
	syncSecure      bool
	syncHookCommand string
	syncPrefix      string
	syncDryRun      bool
)

// syncCmd pushes keys from the xenv source into a CI variable store.
var syncCmd = &cobra.Command{
	Use:   "sync [KEY...]",
	Short: "Push secret keys to a CI variable store such as Codemagic",
	Long: `Resolve keys from the xenv sources and push them to a CI variable
store without ever printing the values.

Two targets are supported:

  codemagic — pushes the variables into a Codemagic variable group via
              the REST API (app id and group required).
  hook      — runs a user-provided shell command once per key, passing
              the key and value through the child's environment as
              XENV_KEY and XENV_VALUE. The command can push to any
              service, from Codemagic legacy APIs to internal tooling.

With no KEY arguments, all keys from the secret file given with -i are
synced. Syncing is only allowed from a secret file; omitting the keys
with no -i file would push the whole process environment.

Values are sent only in request bodies and child environments. Output
names keys and statuses only.

Examples:
  xenv sync API_KEY DATABASE_URL -i .env --target codemagic \
      --app-id 60a0b1c2d3e4f56789abcdef --group deploy
  xenv sync -i .env --target codemagic --group deploy --prefix NDK_
  xenv sync -i .env --target hook \
      --command 'codemagic-cli var set --group deploy "$XENV_KEY" "$XENV_VALUE"'
  xenv sync -i .env --target hook \
      --command './push-var.sh "$XENV_KEY" "$XENV_VALUE"' --dry-run

The Codemagic API token is read from the CODEMAGIC_API_TOKEN environment
variable, or from the sources with --token-key so the token itself can
live in the secret file.
`,
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && inputFile == "" {
			return fmt.Errorf("no keys given; pass KEY arguments or a secret file with -i")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		manager, _, err := newSourceManager()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}

		// Resolve every requested key up front; fail fast if any is
		// missing, before anything is pushed.
		vars := make(map[string]string)
		if len(args) > 0 {
			for _, key := range args {
				val, found := manager.Lookup(key)
				if !found {
					fmt.Fprintf(os.Stderr, "Error: key %q not found in any source\n", key)
					os.Exit(1)
				}
				vars[key] = val
			}
		} else {
			vars = manager.All()
		}

		if syncPrefix != "" {
			renamed := make(map[string]string, len(vars))
			for key, val := range vars {
				renamed[syncPrefix+key] = val
			}
			vars = renamed
		}

		target, err := buildSyncTarget(manager)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}

		names := make([]string, 0, len(vars))
		for name := range vars {
			names = append(names, name)
		}
		sort.Strings(names)

		if syncDryRun {
			fmt.Fprintf(os.Stderr, "Would sync %d variables to %s: %s\n", len(names), syncTargetFlag, strings.Join(names, " "))
			return
		}

		if err := target.Sync(vars); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}

		fmt.Fprintf(os.Stderr, "Synced %d variables to %s: %s\n", len(names), syncTargetFlag, strings.Join(names, " "))
	},
}

// buildSyncTarget validates flags and constructs the target for
// syncTargetFlag. The token for the Codemagic target is resolved from
// CODEMAGIC_API_TOKEN or, with --token-key, from the sources.
func buildSyncTarget(manager managerLookup) (syncTarget, error) {
	switch syncTargetFlag {
	case "codemagic":
		if syncAppID == "" {
			return nil, fmt.Errorf("--app-id is required for the codemagic target")
		}
		if syncGroup == "" {
			return nil, fmt.Errorf("--group is required for the codemagic target")
		}
		token := os.Getenv("CODEMAGIC_API_TOKEN")
		if syncTokenKey != "" {
			val, found := manager.Lookup(syncTokenKey)
			if !found {
				return nil, fmt.Errorf("token key %q not found in any source", syncTokenKey)
			}
			token = val
		}
		if token == "" {
			return nil, fmt.Errorf("no API token: set CODEMAGIC_API_TOKEN or pass --token-key")
		}
		apiURL := syncAPIURL
		if apiURL == "" {
			apiURL = "https://api.codemagic.io"
		}
		return newCodemagicTarget(apiURL, syncAppID, syncGroup, token, syncSecure), nil
	case "hook":
		if syncHookCommand == "" {
			return nil, fmt.Errorf("--command is required for the hook target")
		}
		return newHookTarget(syncHookCommand), nil
	case "":
		return nil, fmt.Errorf("--target is required (codemagic or hook)")
	default:
		return nil, fmt.Errorf("unknown target %q (supported: codemagic, hook)", syncTargetFlag)
	}
}

// managerLookup is the subset of *source.Manager that target construction
// needs.
type managerLookup interface {
	Lookup(key string) (string, bool)
}

func init() {
	rootCmd.AddCommand(syncCmd)

	syncCmd.Flags().StringVarP(&syncTargetFlag, "target", "t", "", "Sync target: codemagic or hook")
	syncCmd.Flags().StringVar(&syncAppID, "app-id", "", "Codemagic app id (codemagic target)")
	syncCmd.Flags().StringVar(&syncGroup, "group", "", "Codemagic variable group name (codemagic target)")
	syncCmd.Flags().StringVar(&syncTokenKey, "token-key", "", "Key in the sources holding the Codemagic API token")
	syncCmd.Flags().StringVar(&syncAPIURL, "api-url", "", "Codemagic API base URL (default https://api.codemagic.io)")
	syncCmd.Flags().BoolVar(&syncSecure, "secure", true, "Mark Codemagic variables as secure")
	syncCmd.Flags().StringVar(&syncHookCommand, "command", "", "Shell command run per key (hook target; XENV_KEY/XENV_VALUE env)")
	syncCmd.Flags().StringVar(&syncPrefix, "prefix", "", "Prefix added to each variable name")
	syncCmd.Flags().BoolVar(&syncDryRun, "dry-run", false, "Print which keys would be synced without pushing")

	syncCmd.MarkFlagRequired("target")
}
