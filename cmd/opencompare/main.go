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
//	opencompare original.docx modified.docx --engine=text
//	opencompare original.docx modified.pdf
//	opencompare original.docx modified.docx --out redline.docx
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/extract"
	"github.com/bauernkonig/open-compare/internal/render"
	"github.com/bauernkonig/open-compare/internal/report"
)

func main() {
	var (
		engineName = flag.String("engine", diff.DefaultStrategy, "diff strategy: structural (default) or text")
		outPath    = flag.String("out", "", "write a tracked-changes .docx to this path (left document must be .docx)")
		quiet      = flag.Bool("quiet", false, "suppress the text report")
	)
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: opencompare [flags] <left> <right>\n\nFlags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() != 2 {
		flag.Usage()
		os.Exit(2)
	}
	leftPath, rightPath := flag.Arg(0), flag.Arg(1)

	strategies := diff.Strategies()
	strategy, ok := strategies[*engineName]
	if !ok {
		fmt.Fprintf(os.Stderr, "error: unknown engine %q (available: structural, text)\n", *engineName)
		os.Exit(2)
	}

	left, err := extract.Extract(leftPath)
	if err != nil {
		fail(err)
	}
	right, err := extract.Extract(rightPath)
	if err != nil {
		fail(err)
	}

	cs := diff.Compare(left, right, strategy)

	if !*quiet {
		fmt.Print(report.Text(cs, strategy.Name()))
	}

	if *outPath != "" {
		if err := render.TrackedChanges(left, cs, *outPath); err != nil {
			fail(err)
		}
		if !*quiet {
			fmt.Printf("\nTracked-changes document written to %s\n", *outPath)
		}
	}

	// Exit code 1 when documents differ, 0 when equivalent. Handy in scripts.
	if cs.Stats.Deleted > 0 || cs.Stats.Inserted > 0 || cs.Stats.Modified > 0 {
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}
