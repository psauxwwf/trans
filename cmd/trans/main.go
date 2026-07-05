package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"trans/internal/trans"

	"github.com/charmbracelet/fang"
	"github.com/spf13/cobra"
)

func translate(target, source *string) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		text, err := readInput(args)
		if err != nil {
			return errors.Join(
				cmd.Help(),
				err,
			)
		}
		_, translations, err :=
			trans.
				New(*target).
				Translate(text, *source)
		if err != nil {
			return fmt.Errorf("translate error: %w", err)
		}
		cmd.Println(strings.Join(translations, " "))
		return nil
	}
}

func main() {
	var (
		source string
		target string
	)

	list := &cobra.Command{
		Use:     "list",
		Aliases: []string{"l"},
		Short:   "List available languages",
		Long:    "Show a list of all available languages that can be used as source or target for translation.",
		Example: `  # Show all available languages
  trans list

  # The same, but using the command alias
  trans l`,
		RunE: func(cmd *cobra.Command, args []string) error {
			for _, lang := range trans.Langs {
				cmd.Printf("%-8s %s\n", lang.Code, lang.Name)
			}
			return nil
		},
	}

	cmd := &cobra.Command{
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
		RunE: translate(&target, &source),
	}

	cmd.Flags().StringVarP(&source, "source", "s", "auto", "Source language")
	cmd.Flags().StringVarP(&target, "target", "t", "ru", "Target language")

	cmd.SetHelpCommand(&cobra.Command{Hidden: true})
	cmd.AddCommand(list)
	cmd.SetArgs(normalizeArgs(os.Args[1:]))

	if err := fang.Execute(context.Background(), cmd, fang.WithoutVersion()); err != nil {
		os.Exit(1)
	}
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

func readInput(args []string) (string, error) {
	if len(args) > 0 {
		return args[len(args)-1], nil
	}

	stat, err := os.Stdin.Stat()
	if err != nil {
		return "", fmt.Errorf("failed to stat stdin: %w", err)
	}

	// stdin is not a terminal => there is data from pipe/redirect
	if (stat.Mode() & os.ModeCharDevice) == 0 {
		bytes, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", fmt.Errorf("failed to read from stdin: %w", err)
		}
		text := strings.TrimSpace(string(bytes))
		if text == "" {
			return "", fmt.Errorf("no input text provided: stdin is empty")
		}
		return text, nil
	}

	return "", fmt.Errorf("no input text provided: pass [text] argument or pipe data to stdin")
}
