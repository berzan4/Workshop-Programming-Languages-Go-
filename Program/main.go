package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseOptions(args)
	if err != nil {
		fmt.Fprintln(stderr, "searcher:", err)
		fmt.Fprintln(stderr, "Try 'searcher --help' for usage.")
		return 2
	}
	if opts.help {
		fmt.Fprint(stdout, helpText())
		return 0
	}
	matcher, err := compileMatcher(opts.pattern, opts.ignoreCase)
	if err != nil {
		fmt.Fprintln(stderr, "searcher: invalid regular expression:", err)
		return 2
	}
	paths, walkErrs := collectFiles(opts.paths, opts.hidden)
	failed := len(walkErrs) > 0
	for _, err := range walkErrs {
		fmt.Fprintln(stderr, "searcher:", err)
	}
	writer := bufio.NewWriterSize(stdout, 64*1024)
	output := fileOutput{writer: writer, opts: opts}
	processFiles(paths, opts, matcher, func(result fileResult) {
		if result.err != nil {
			failed = true
			fmt.Fprintln(stderr, "searcher:", result.err)
		}
		if err := output.accept(result); err != nil {
			failed = true
		}
	})
	if err := writer.Flush(); err != nil {
		failed = true
		fmt.Fprintln(stderr, "searcher: output:", err)
	}
	if output.err != nil {
		fmt.Fprintln(stderr, "searcher: output:", output.err)
	}
	if failed {
		return 2
	}
	if !output.matched {
		return 1
	}
	return 0
}
