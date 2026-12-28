// Command opencompare compares two documents and optionally writes a
// tracked-changes .docx showing what changed.
//
// Usage:
//
//	opencompare [flags] <left> <right>
//
// Examples:
//
//	opencompare original.docx modified.docx
//	opencompare --engine=text original.docx modified.docx
//	opencompare original.docx modified.pdf
//	opencompare --out redline.docx original.docx modified.docx
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/model"
	"github.com/bauernkonig/open-compare/internal/report"
	"github.com/bauernkonig/open-compare/internal/service"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// Reserve 1 exclusively for a successful comparison with differences.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("opencompare", flag.ContinueOnError)
	flags.SetOutput(stderr)
	engine := flags.String("engine", diff.DefaultStrategy, "diff strategy: structural (default) or text")
	out := flags.String("out", "", "write a tracked-changes .docx to this path (left document must be .docx)")
	format := flags.String("format", "text", "report format on stdout: text, json or html")
	quiet := flags.Bool("quiet", false, "suppress all report output on stdout")
	flags.Usage = func() {
		fmt.Fprint(stderr, "Usage: opencompare [flags] <left> <right>\n\nFlags:\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 2 {
		flags.Usage()
		return 2
	}
	switch *format {
	case "text", "json", "html":
	default:
		fmt.Fprintf(stderr, "error: unknown report format %q (choose text, json or html)\n", *format)
		return 2
	}

	var cs *model.ChangeSet
	var export func(string) error
	var err error
	if *out != "" {
		cs, export, err = service.CompareForExport(flags.Arg(0), flags.Arg(1), *engine)
	} else {
		cs, _, err = service.Compare(flags.Arg(0), flags.Arg(1), *engine)
	}
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		if errors.Is(err, service.ErrUnknownEngine) {
			return 2
		}
		return 3
	}
	if !*quiet {
		switch *format {
		case "json":
			err = report.JSON(stdout, cs)
		case "html":
			err = report.HTML(stdout, cs)
		default:
			_, err = io.WriteString(stdout, report.Text(cs, cs.Engine))
		}
		if err != nil {
			fmt.Fprintln(stderr, "error writing report:", err)
			return 3
		}
	}
	if export != nil {
		if err := export(*out); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 3
		}
		if !*quiet && *format == "text" {
			if _, err := fmt.Fprintf(stdout, "\nTracked-changes document written to %s\n", *out); err != nil {
				fmt.Fprintln(stderr, "error writing status:", err)
				return 3
			}
		}
	}
	if cs.Stats.Deleted > 0 || cs.Stats.Inserted > 0 || cs.Stats.Modified > 0 {
		return 1
	}
	return 0
}
