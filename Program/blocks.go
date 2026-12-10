package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"sync"
)

const blockSize = 1024 * 1024
const largeFileThreshold = 16 * blockSize

type blockJob struct {
	index, firstLine int
	data             []byte
}

type blockResult struct {
	index int
	data  *spool
	err   error
}

type blockReadStatus struct {
	binary bool
	err    error
}

// Newline-aligned blocks with absolute line numbers and ordered output
// Context searches use streaming instead to handle block boundaries
func searchLargeFile(path string, opts options, matcher matcher) (result fileResult) {
	result.path = path
	f, err := os.Open(path)
	if err != nil {
		result.err = err
		return
	}
	defer f.Close()
	workers := min(opts.workers, 16)
	jobs := make(chan blockJob, workers)
	results := make(chan blockResult, workers)
	slots := make(chan struct{}, workers*2)
	status := make(chan blockReadStatus, 1)
	pool := sync.Pool{New: func() any { return make([]byte, blockSize) }}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				r := scanBlock(job, path, opts, matcher)
				if cap(job.data) <= 2*blockSize {
					pool.Put(job.data[:blockSize])
				}
				results <- r
			}
		}()
	}
	go func() {
		defer close(jobs)
		status <- readBlocks(f, jobs, slots, &pool)
	}()
	go func() { wg.Wait(); close(results) }()

	data := &spool{}
	defer func() {
		if result.data == nil {
			data.close()
		}
	}()
	pending := make(map[int]blockResult, workers*2)
	next := 0
	matched := false
	for done := range results {
		pending[done.index] = done
		for {
			r, ok := pending[next]
			if !ok {
				break
			}
			if r.err != nil && result.err == nil {
				result.err = r.err
			}
			if r.data != nil {
				if result.err == nil {
					if err := r.data.copyTo(data); err != nil {
						result.err = err
					}
					matched = true
				}
				r.data.close()
			}
			delete(pending, next)
			next++
			<-slots
		}
	}
	readStatus := <-status
	if readStatus.err != nil && result.err == nil {
		result.err = readStatus.err
	}
	if result.err != nil {
		result.err = fmt.Errorf("%s: %w", path, result.err)
		return
	}
	if !readStatus.binary && matched {
		result.data = data
	}
	return
}

func readBlocks(f *os.File, jobs chan<- blockJob, slots chan struct{}, pool *sync.Pool) blockReadStatus {
	reader := bufio.NewReaderSize(f, readerSize)
	firstLine, index := 1, 0
	for {
		slots <- struct{}{}
		b := pool.Get().([]byte)[:blockSize]
		n, err := io.ReadFull(reader, b)
		b = b[:n]
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			<-slots
			return blockReadStatus{err: err}
		}
		if n == 0 {
			<-slots
			return blockReadStatus{}
		}
		if bytes.IndexByte(b, 0) >= 0 {
			<-slots
			return blockReadStatus{binary: true}
		}
		eof := err != nil
		if !eof && b[len(b)-1] != '\n' {
			// Extend block to next newline and avoid allocations for short suffixes
			for {
				suffix, e := reader.ReadSlice('\n')
				if bytes.IndexByte(suffix, 0) >= 0 {
					<-slots
					return blockReadStatus{binary: true}
				}
				b = append(b, suffix...)
				if e == bufio.ErrBufferFull {
					continue
				}
				if e != nil && e != io.EOF {
					<-slots
					return blockReadStatus{err: e}
				}
				eof = e == io.EOF
				break
			}
		}
		lines := bytes.Count(b, []byte{'\n'})
		if b[len(b)-1] != '\n' {
			lines++
		}
		jobs <- blockJob{index: index, firstLine: firstLine, data: b}
		firstLine += lines
		index++
		if eof {
			return blockReadStatus{}
		}
	}
}

func scanBlock(job blockJob, path string, opts options, matcher matcher) blockResult {
	result := blockResult{index: job.index}
	data := &spool{}
	defer func() {
		if result.data == nil {
			data.close()
		}
	}()
	out := lineOutput{opts: opts, path: path, matcher: matcher, data: data}
	remaining := job.data
	for number := job.firstLine; len(remaining) > 0; number++ {
		line := remaining
		if i := bytes.IndexByte(remaining, '\n'); i >= 0 {
			line, remaining = remaining[:i], remaining[i+1:]
		} else {
			remaining = nil
		}
		if matcher.fast(line) {
			if err := out.emit(number, line, true); err != nil {
				result.err = err
				return result
			}
		}
	}
	if out.last != 0 {
		result.data = data
	}
	return result
}
