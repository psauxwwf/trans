// Command trans translates text from an argument or standard input using Google
// Translate.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"charm.land/fang/v2"
	"github.com/spf13/cobra"

	"trans/internal/trans"
)

var (
	version = "dev"
	commit  = "none"
)

type config struct {
	source string
	target string
}

type translator interface {
	Translate(ctx context.Context, text string, source ...string) (string, []string, error)
}

var errNoInput = errors.New("no input text provided")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd := rootCmd()
	cmd.SetArgs(normalizeArgs(os.Args[1:]))
	if err := fang.Execute(ctx, cmd,
		fang.WithVersion(version),
		fang.WithCommit(commit),
	); err != nil {
		os.Exit(1)
	}
}

func rootCmd() *cobra.Command {
	var cfg config

	root := &cobra.Command{
		Use:   "trans [text]",
		Short: "Google Translate CLI",
		Long:  "Translate input from stdin or from the last positional argument to the target language using Google Translate API.",
		CompletionOptions: cobra.CompletionOptions{
			DisableDefaultCmd: true,
		},
		Example: `  # Translate a string passed as an argument
  trans -t ru "Hello, world"

  # Translate text from stdin (source language is detected automatically)
  echo "How are you?" | trans -t ru

  # Translate with stderr
  task build 2>&1 | trans

  # Explicitly specify source and target languages (short flags)
  trans -s en -t de "Good morning"

  # Explicitly specify source and target languages (long flags)
  trans --source en --target de "Good morning"

  # Show all available languages
  trans list`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			tr := trans.New(cfg.target, &http.Client{Timeout: 10 * time.Second})
			err := run(cmd.Context(), cfg, args, os.Stdin, isTerminal(os.Stdin), cmd.OutOrStdout(), tr)
			if errors.Is(err, errNoInput) {
				_ = cmd.Help()
			}
			return err
		},
	}

	root.Flags().StringVarP(&cfg.source, "source", "s", "auto", "Source language")
	root.Flags().StringVarP(&cfg.target, "target", "t", "ru", "Target language")

	list := &cobra.Command{
		Use:     "list",
		Aliases: []string{"l"},
		Short:   "List available languages",
		Long:    "Show a list of all available languages that can be used as source or target for translation.",
		Example: `  # Show all available languages
  trans list

  # The same, but using the command alias
  trans l`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			for _, lang := range trans.Langs {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%-8s %s\n", lang.Code, lang.Name); err != nil {
					return fmt.Errorf("write output: %w", err)
				}
			}
			return nil
		},
	}

	root.AddCommand(list)
	return root
}

func run(ctx context.Context, cfg config, args []string, stdin io.Reader, stdinIsTerminal bool, output io.Writer, tr translator) error {
	text, err := readInput(args, stdin, stdinIsTerminal)
	if err != nil {
		return err
	}

	_, translations, err := tr.Translate(ctx, text, cfg.source)
	if err != nil {
		return fmt.Errorf("translate error: %w", err)
	}

	if _, err := fmt.Fprintln(output, strings.Join(translations, " ")); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}

func normalizeArgs(args []string) []string {
	knownCommands := map[string]struct{}{
		"l":    {},
		"list": {},
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]

		switch {
		case arg == "--":
			return args
		case arg == "-s" || arg == "--source" || arg == "-t" || arg == "--target":
			i++
		case strings.HasPrefix(arg, "--source=") ||
			strings.HasPrefix(arg, "--target=") ||
			strings.HasPrefix(arg, "-s=") ||
			strings.HasPrefix(arg, "-t=") ||
			strings.HasPrefix(arg, "-"):
			continue
		default:
			if i == 0 {
				if _, ok := knownCommands[arg]; ok {
					return args
				}
			}

			normalized := append([]string{}, args[:i]...)
			normalized = append(normalized, "--")
			normalized = append(normalized, args[i:]...)
			return normalized
		}
	}

	return args
}

func isTerminal(f *os.File) bool {
	stat, err := f.Stat()
	if err != nil {
		return false
	}
	return stat.Mode()&os.ModeCharDevice != 0
}

func readInput(args []string, stdin io.Reader, stdinIsTerminal bool) (string, error) {
	if len(args) > 0 {
		return args[len(args)-1], nil
	}

	// stdin is not a terminal => there is data from pipe/redirect
	if !stdinIsTerminal {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return "", fmt.Errorf("failed to read from stdin: %w", err)
		}
		text := strings.TrimSpace(string(data))
		if text == "" {
			return "", fmt.Errorf("%w: stdin is empty", errNoInput)
		}
		return text, nil
	}

	return "", fmt.Errorf("%w: pass [text] argument or pipe data to stdin", errNoInput)
}
