// Command harness turns anime episodes into short Japanese lessons.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ezaz-ahmed/anime-harness/internal/pipeline"
)

const usage = `usage:
  anime-harness <video or folder> [--clips 10] [--series <name>] [--force]
        makes every possible clip, or at most --clips

the same in two steps:
  anime-harness ingest <video or folder> --series <name> [--force]
  anime-harness run --series <name> [--clips 50] [--only <lineId,lineId>] [--force]
        --only makes just those clips`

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
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return errors.New(usage)
	}
	cmd, path, most := "all", "", 0
	if args[0] == "ingest" || args[0] == "run" {
		cmd, args = args[0], args[1:]
	}
	if cmd == "run" {
		most = 50
	} else if len(args) > 0 {
		path, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	series := fs.String("series", "", "short name of the show")
	clips := fs.Int("clips", most, "most word clips to make, 0 for all")
	only := fs.String("only", "", "make just the clips of these line IDs")
	force := fs.Bool("force", false, "redo finished steps")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("do not know what to do with %q; put quotes around a path with spaces\n%s", fs.Args(), usage)
	}
	if cmd != "run" {
		var err error
		if path, err = filepath.Abs(path); err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("%w\n%s", err, usage)
		}
		if cmd == "all" && *series == "" {
			*series = pipeline.SeriesName(path, info.IsDir())
		}
	}
	if !plainName.MatchString(*series) {
		return fmt.Errorf("--series must be a short name of letters, digits, - and _\n%s", usage)
	}
	if err := enterProject(); err != nil {
		return err
	}
	if cmd != "run" {
		fmt.Printf("listening to %s\n", filepath.Base(path))
		if err := pipeline.Ingest(ctx, path, filepath.Join("data", *series), *force); err != nil || cmd == "ingest" {
			return err
		}
	}
	if err := pipeline.Run(ctx, *series, *clips, *only, *force); err != nil {
		return err
	}
	out, err := filepath.Abs(filepath.Join("export", *series))
	if err != nil {
		return err
	}
	fmt.Println("\nyour clips:", out)
	if distro := os.Getenv("WSL_DISTRO_NAME"); distro != "" {
		fmt.Println("in Windows:", `\\wsl.localhost\`+distro+strings.ReplaceAll(out, "/", `\`))
	}
	return nil
}

// enterProject goes to the project folder, where the program is, and lets it find the FFmpeg in bin/.
func enterProject() error {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return err
	}
	for _, dir := range []string{filepath.Dir(exe), filepath.Dir(filepath.Dir(exe)), "."} {
		if _, err := os.Stat(filepath.Join(dir, "workers", "speak.py")); err != nil {
			continue
		}
		if err := os.Chdir(dir); err != nil {
			return err
		}
		bin, err := filepath.Abs("bin")
		if err != nil {
			return err
		}
		return os.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	return errors.New("cannot find the project folder; keep anime-harness inside it")
}
