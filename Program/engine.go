package main

import (
	"bufio"
	"bytes"
	"os"
	"regexp"
	"regexp/syntax"
	"runtime"
	"sync"
)

const parallelEnabled = true
const readerSize = 64 * 1024

func defaultWorkers() int { return min(runtime.GOMAXPROCS(0), 16) }

// Byte search for literal patterns, mandatory literal prefilter otherwise
// Case-folded literals require the regex engine
func matchFunction(re *regexp.Regexp, pattern string) func([]byte) bool {
	parsed, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return re.Match
	}
	if parsed.Op == syntax.OpLiteral && parsed.Flags&syntax.FoldCase == 0 {
		literal := []byte(string(parsed.Rune))
		// regexp treats invalid UTF-8 as RuneError
		if !bytes.Contains(literal, []byte("\uFFFD")) {
			return func(line []byte) bool { return bytes.Contains(line, literal) }
		}
	}
	literal := []byte(requiredLiteral(parsed))
	if len(literal) >= 2 && !bytes.Contains(literal, []byte("\uFFFD")) {
		return func(line []byte) bool { return bytes.Contains(line, literal) && re.Match(line) }
	}
	return re.Match
}

// Mandatory case-sensitive substring if known
// Skip alternatives and optional expressions to avoid false negatives
func requiredLiteral(re *syntax.Regexp) string {
	switch re.Op {
	case syntax.OpLiteral:
		if re.Flags&syntax.FoldCase == 0 {
			return string(re.Rune)
		}
	case syntax.OpCapture, syntax.OpPlus:
		return requiredLiteral(re.Sub[0])
	case syntax.OpRepeat:
		if re.Min > 0 {
			return requiredLiteral(re.Sub[0])
		}
	case syntax.OpConcat:
		best := ""
		for _, sub := range re.Sub {
			if s := requiredLiteral(sub); len(s) > len(best) {
				best = s
			}
		}
		return best
	}
	return ""
}

// Read directly from the buffer and reuse scratch space for long lines
func readLine(r *bufio.Reader, scratch *[]byte) ([]byte, error) {
	line, err := r.ReadSlice('\n')
	if err != bufio.ErrBufferFull {
		return line, err
	}
	b := append((*scratch)[:0], line...)
	for err == bufio.ErrBufferFull {
		line, err = r.ReadSlice('\n')
		b = append(b, line...)
	}
	*scratch = b
	return b, err
}

type job struct {
	index int
	path  string
}
type completed struct {
	index  int
	result fileResult
}

// Bounded worker pool with a sliding window for pending results
// Coordinator writes results in filename order
func processFiles(paths []string, opts options, matcher matcher, accept func(fileResult)) {
	if len(paths) == 1 && opts.workers > 1 && !opts.hasContext() {
		if info, err := os.Stat(paths[0]); err == nil && info.Size() >= largeFileThreshold {
			accept(searchLargeFile(paths[0], opts, matcher))
			return
		}
	}
	workers := min(opts.workers, len(paths))
	if workers <= 1 {
		for _, path := range paths {
			accept(searchFile(path, opts, matcher))
		}
		return
	}
	// Limit open files
	workers = min(workers, 256)
	jobs := make(chan job, workers)
	results := make(chan completed, workers)
	slots := make(chan struct{}, workers*2)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				results <- completed{j.index, searchFile(j.path, opts, matcher)}
			}
		}()
	}
	go func() {
		for i, path := range paths {
			slots <- struct{}{}
			jobs <- job{i, path}
		}
		close(jobs)
	}()
	go func() { wg.Wait(); close(results) }()
	pending := make(map[int]fileResult, workers*2)
	next := 0
	for done := range results {
		pending[done.index] = done.result
		for {
			r, ok := pending[next]
			if !ok {
				break
			}
			accept(r)
			delete(pending, next)
			next++
			<-slots
		}
	}
}
