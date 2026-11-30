package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"xenv/source"

	"github.com/spf13/cobra"
)

var (
	inputFile  string
	jsonOutput bool
)

// sourceEnvironment labels the process environment when it is the active
// source. It is the value reported in JSON "source" fields and stderr notes.
const sourceEnvironment = "environment"

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:   "xenv",
	Short: "AI optimized secret reader and redactor",
	// Uncomment the following line if your bare application
	// has an action associated with it:
	// Run: func(cmd *cobra.Command, args []string) { },
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&inputFile, "input", "i", "", "Path to the secret file")
	rootCmd.PersistentFlags().BoolVarP(&jsonOutput, "json", "j", false, "Output in AI-friendly JSON format")
}

// newSourceManager builds the source chain shared by every command. An input
// file, when provided and readable, is used as the source; otherwise the
// process environment is used. A missing file also falls back to the
// environment instead of failing.
//
// The returned activeSource describes which source actually won: the
// constant sourceEnvironment, or the path of the file that was read.
// Commands surface it in their output so a silent fallback cannot go
// unnoticed. When the requested file was missing, a warning is written to
// stderr because the caller explicitly asked for that file.
func newSourceManager() (*source.Manager, string, error) {
	var sources []source.Source
	activeSource := ""

	if inputFile != "" {
		fileSource, err := source.NewFileSource(inputFile)
		if err == nil {
			sources = append(sources, fileSource)
			activeSource = inputFile
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, "", err
		}
	}

	if len(sources) == 0 {
		if inputFile != "" {
			fmt.Fprintf(os.Stderr, "Warning: input file %q not found; falling back to the process environment\n", inputFile)
		}
		sources = append(sources, &source.SystemSource{})
		activeSource = sourceEnvironment
	}

	return source.NewManager(sources...), activeSource, nil
}

// printJSON writes v as JSON without HTML-escaping, so characters like < and >
// used by the state labels stay readable.
func printJSON(v interface{}) {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(v)
}
