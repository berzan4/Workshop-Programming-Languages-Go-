package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
)

type savedLine struct {
	number int
	text   []byte
}

// Circular buffer for preceding context, reuse line buffers when full
type history struct {
	lines       []savedLine
	next, limit int
}

func (h *history) add(number int, line []byte) {
	if h.limit == 0 {
		return
	}
	if len(h.lines) < h.limit {
		h.lines = append(h.lines, savedLine{number, append([]byte(nil), line...)})
		return
	}
	h.lines[h.next].number = number
	h.lines[h.next].text = append(h.lines[h.next].text[:0], line...)
	h.next = (h.next + 1) % h.limit
}

func (h *history) emit(o *lineOutput) error {
	for i := range h.lines {
		line := h.lines[(h.next+i)%len(h.lines)]
		if line.number > o.last {
			if err := o.emit(line.number, line.text, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func searchFile(path string, opts options, matcher matcher) (result fileResult) {
	result.path = path
	f, err := os.Open(path)
	if err != nil {
		result.err = err
		return
	}
	defer f.Close()
	reader := bufio.NewReaderSize(f, readerSize)
	data := &spool{}
	// Transfer spool ownership only on successful text searches
	defer func() {
		if result.data == nil {
			data.close()
		}
	}()
	out := lineOutput{opts: opts, path: path, matcher: matcher, data: data}
	previous := history{limit: opts.before}
	remaining := 0
	var scratch []byte
	for number := 1; ; number++ {
		line, err := readLine(reader, &scratch)
		if err != nil && err != io.EOF {
			result.err = fmt.Errorf("%s: %w", path, err)
			return
		}
		if len(line) == 0 && err == io.EOF {
			break
		}
		// NUL byte: discard all results
		if bytes.IndexByte(line, 0) >= 0 {
			return
		}
		if len(line) > 0 && line[len(line)-1] == '\n' {
			line = line[:len(line)-1]
		}
		matched := matcher.fast(line)
		if matched {
			if e := previous.emit(&out); e != nil {
				result.err = fmt.Errorf("%s: %w", path, e)
				return
			}
			if e := out.emit(number, line, true); e != nil {
				result.err = fmt.Errorf("%s: %w", path, e)
				return
			}
			remaining = opts.after
		} else if remaining > 0 {
			if e := out.emit(number, line, false); e != nil {
				result.err = fmt.Errorf("%s: %w", path, e)
				return
			}
			remaining--
		}
		if opts.before > 0 {
			previous.add(number, line)
		}
		if err == io.EOF {
			break
		}
	}
	if out.last != 0 {
		result.data = data
	}
	return
}
