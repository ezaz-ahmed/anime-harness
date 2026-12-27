// Command harness turns anime episodes into short Japanese lessons.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"

	"github.com/ezaz-ahmed/anime-harness/internal/pipeline"
)

const usage = `usage (from the project folder):
  harness ingest <season-folder> --series <name> [--force]
  harness run --series <name> [--clips 50] [--force]`

// The name becomes a folder and part of an FFmpeg filter.
var plainName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func main() {
	// Ctrl-C cancels the context, which stops any running FFmpeg or Python.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "harness:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("missing command\n%s", usage)
	}
	cmd, args := args[0], args[1:]
	folder := ""
	if cmd == "ingest" && len(args) > 0 {
		folder, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	series := fs.String("series", "", "short name of the series")
	clips := fs.Int("clips", 50, "most clips to make")
	force := fs.Bool("force", false, "redo finished steps")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !plainName.MatchString(*series) {
		return fmt.Errorf("--series must be a short name of letters, digits, - and _\n%s", usage)
	}
	dir := filepath.Join("data", *series)
	switch cmd {
	case "ingest":
		return pipeline.Ingest(ctx, folder, dir, *force)
	case "run":
		return pipeline.Run(ctx, *series, *clips, *force)
	}
	return fmt.Errorf("unknown command %q\n%s", cmd, usage)
}
