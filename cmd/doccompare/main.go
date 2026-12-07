// Command doccompare compares two documents and optionally writes a
// tracked-changes .docx showing what changed.
//
// Usage:
//
//	doccompare [flags] <left> <right>
//
// Examples:
//
//	doccompare original.docx modified.docx
//	doccompare original.docx modified.docx --engine=text
//	doccompare original.docx modified.pdf
//	doccompare original.docx modified.docx --out redline.docx
package main

import (
	"flag"
	"fmt"
	"os"

	"doccompare/internal/diff"
	"doccompare/internal/extract"
	"doccompare/internal/render"
	"doccompare/internal/report"
)

func main() {
	var (
		engineName = flag.String("engine", diff.DefaultStrategy, "diff strategy: structural (default) or text")
		outPath    = flag.String("out", "", "write a tracked-changes .docx to this path (left document must be .docx)")
		quiet      = flag.Bool("quiet", false, "suppress the text report")
	)
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: doccompare [flags] <left> <right>\n\nFlags:\n")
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
