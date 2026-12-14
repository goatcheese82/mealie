// Command mealie-import copies the data of a Mealie 3.33 backup into the
// database and the data folder of this server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/goatcheese82/mealie/server/internal/config"
	"github.com/goatcheese82/mealie/server/internal/database"
	"github.com/goatcheese82/mealie/server/internal/mealieimport"
	"github.com/goatcheese82/mealie/server/internal/media"
)

const usage = `Usage: mealie-import [flags] <backup.zip>

Copies a Mealie 3.33 backup into this server: groups, households, users,
labels, tags, categories, tools, units, foods and recipes with their
images and attached files.

The database must be empty: run the import before the first person makes
an account. The import reads DATABASE_URL and DATA_DIR, the same as the
server.

Flags:
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("mealie-import", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, usage)
		flags.PrintDefaults()
	}
	var opt mealieimport.Options
	flags.BoolVar(&opt.DryRun, "dry-run", false, "check the backup against the database and write nothing that stays. It makes the tables of an empty database")
	flags.BoolVar(&opt.AnyVersion, "any-version", false, "also read a backup that is not from Mealie 3.33. Data can be missing")
	flags.BoolVar(&opt.NoImages, "no-images", false, "leave out the recipe images")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return 2
	}
	opt.Progress = func(line string) { fmt.Fprintln(stderr, line) }

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	report, err := importBackup(ctx, flags.Arg(0), opt, stderr)
	if report != nil {
		printReport(stdout, flags.Arg(0), report)
	}
	if err != nil {
		fmt.Fprintln(stderr, "mealie-import:", err)
		return 1
	}
	return 0
}

func importBackup(ctx context.Context, path string, opt mealieimport.Options, stderr io.Writer) (*mealieimport.Report, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	// The migration lines are of no use here. Errors still show.
	log := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

	backup, err := mealieimport.Open(path)
	if err != nil {
		return nil, err
	}
	defer backup.Close()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool, log); err != nil {
		return nil, err
	}
	if opt.Zone, err = cfg.Location(); err != nil {
		return nil, err
	}
	return mealieimport.Run(ctx, pool, media.New(cfg.DataDir), backup, opt)
}

func printReport(w io.Writer, path string, r *mealieimport.Report) {
	fmt.Fprintf(w, "Backup: %s (database version %s)\n\n", path, r.Version)
	if r.DryRun {
		fmt.Fprintln(w, "Dry run: nothing was kept. The import would write:")
	} else {
		fmt.Fprintln(w, "Imported:")
	}
	printCounts(w, r.Imported)
	if len(r.NotImported) > 0 {
		fmt.Fprintln(w, "\nIn the backup, and not imported by this version:")
		printCounts(w, r.NotImported)
	}
	if len(r.Warnings) > 0 {
		fmt.Fprintf(w, "\nWarnings (%d):\n", len(r.Warnings))
		for _, warning := range r.Warnings {
			fmt.Fprintf(w, "  - %s\n", warning)
		}
	}
}

func printCounts(w io.Writer, counts []mealieimport.Count) {
	for _, c := range counts {
		fmt.Fprintf(w, "  %7d  %s\n", c.N, c.Name)
	}
}
