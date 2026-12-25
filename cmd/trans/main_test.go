package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

type fakeTranslator struct {
	text         string
	source       string
	translations []string
	err          error
}

func (f *fakeTranslator) Translate(ctx context.Context, text string, source ...string) (string, []string, error) {
	f.text = text
	if len(source) > 0 {
		f.source = source[0]
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	return "en", f.translations, f.err
}

func TestHelp(t *testing.T) {
	cmd := rootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--help"})

	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--source", "--target", "list"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help output missing %q:\n%s", want, out.String())
		}
	}
}

func TestList(t *testing.T) {
	cmd := rootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"list"})

	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "ru") || !strings.Contains(out.String(), "Russian") {
		t.Fatalf("unexpected list output:\n%s", out.String())
	}
}

func TestListRejectsExtraArgument(t *testing.T) {
	cmd := rootCmd()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"list", "extra"})

	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error for extra argument")
	}
}

func TestUnknownFlag(t *testing.T) {
	cmd := rootCmd()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--unknown"})

	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Fatalf("err = %v, want unknown flag error", err)
	}
}

func TestNormalizeArgs(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{
			name: "text argument",
			in:   []string{"hello"},
			want: []string{"--", "hello"},
		},
		{
			name: "flags before text",
			in:   []string{"-t", "de", "hello"},
			want: []string{"-t", "de", "--", "hello"},
		},
		{
			name: "long flags with equals",
			in:   []string{"--target=de", "hello", "world"},
			want: []string{"--target=de", "--", "hello", "world"},
		},
		{
			name: "known command",
			in:   []string{"list"},
			want: []string{"list"},
		},
		{
			name: "known alias",
			in:   []string{"l"},
			want: []string{"l"},
		},
		{
			name: "existing terminator",
			in:   []string{"--", "-hello"},
			want: []string{"--", "-hello"},
		},
		{
			name: "no positional args",
			in:   []string{"-t", "de"},
			want: []string{"-t", "de"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeArgs(tt.in)
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestReadInput(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		stdin       string
		isTerminal  bool
		want        string
		wantNoInput bool
	}{
		{
			name: "argument",
			args: []string{"hello", "world"},
			want: "world",
		},
		{
			name:  "stdin",
			stdin: "  hello \n",
			want:  "hello",
		},
		{
			name:        "empty stdin",
			stdin:       " \n",
			wantNoInput: true,
		},
		{
			name:        "terminal without argument",
			isTerminal:  true,
			wantNoInput: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := readInput(tt.args, strings.NewReader(tt.stdin), tt.isTerminal)
			if tt.wantNoInput {
				if !errors.Is(err, errNoInput) {
					t.Fatalf("err = %v, want errNoInput", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRun(t *testing.T) {
	tr := &fakeTranslator{translations: []string{"Привет", "мир"}}
	var out bytes.Buffer

	err := run(context.Background(), config{source: "en", target: "ru"}, []string{"Hello", "world"}, nil, true, &out, tr)
	if err != nil {
		t.Fatal(err)
	}
	if tr.text != "world" {
		t.Fatalf("text = %q, want %q", tr.text, "world")
	}
	if tr.source != "en" {
		t.Fatalf("source = %q, want %q", tr.source, "en")
	}
	if got, want := out.String(), "Привет мир\n"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestRunFromStdin(t *testing.T) {
	tr := &fakeTranslator{translations: []string{"Привет"}}
	var out bytes.Buffer

	err := run(context.Background(), config{source: "auto", target: "ru"}, nil, strings.NewReader("Hello\n"), false, &out, tr)
	if err != nil {
		t.Fatal(err)
	}
	if tr.text != "Hello" {
		t.Fatalf("text = %q, want %q", tr.text, "Hello")
	}
	if tr.source != "auto" {
		t.Fatalf("source = %q, want %q", tr.source, "auto")
	}
}

func TestRunTranslatorError(t *testing.T) {
	tr := &fakeTranslator{err: errors.New("upstream failed")}
	err := run(context.Background(), config{source: "auto", target: "ru"}, []string{"Hello"}, nil, true, io.Discard, tr)
	if err == nil || !strings.Contains(err.Error(), "translate error: upstream failed") {
		t.Fatalf("err = %v, want wrapped translator error", err)
	}
}

func TestRunCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	tr := &fakeTranslator{translations: []string{"Привет"}}
	err := run(ctx, config{source: "auto", target: "ru"}, []string{"Hello"}, nil, true, io.Discard, tr)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestCommandCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	cmd := rootCmd()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(normalizeArgs([]string{"Hello"}))

	err := cmd.ExecuteContext(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
