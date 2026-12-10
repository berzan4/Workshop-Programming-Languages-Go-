package main

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
)

const highlight = "\x1b[1;31m"
const reset = "\x1b[0m"

type fileResult struct {
	path string
	data *spool
	err  error
}

type fileOutput struct {
	writer  *bufio.Writer
	opts    options
	matched bool
	err     error
}

func (o *fileOutput) accept(r fileResult) error {
	if r.data == nil {
		return o.err
	}
	defer r.data.close()
	if o.err != nil {
		return o.err
	}
	if o.matched {
		if !o.opts.noHeading {
			_, o.err = o.writer.WriteString("\n")
		} else if o.opts.hasContext() {
			_, o.err = o.writer.WriteString("--\n")
		}
	}
	if o.err == nil && !o.opts.noHeading {
		_, o.err = fmt.Fprintln(o.writer, r.path)
	}
	if o.err == nil {
		o.err = r.data.copyTo(o.writer)
	}
	o.matched = true
	return o.err
}

type lineOutput struct {
	opts    options
	path    string
	matcher matcher
	data    io.Writer
	buffer  []byte
	last    int
}

func (o *lineOutput) emit(number int, line []byte, matched bool) error {
	if o.opts.hasContext() && o.last != 0 && number-o.last > 1 {
		if _, err := io.WriteString(o.data, "--\n"); err != nil {
			return err
		}
	}
	sep := byte('-')
	if matched {
		sep = ':'
	}
	b := o.buffer[:0]
	if o.opts.noHeading {
		b = append(b, o.path...)
		b = append(b, sep)
	}
	b = strconv.AppendInt(b, int64(number), 10)
	b = append(b, sep)
	if matched && o.opts.color {
		start := 0
		for _, loc := range o.matcher.re.FindAllIndex(line, -1) {
			b = append(b, line[start:loc[0]]...)
			if loc[0] != loc[1] {
				b = append(b, highlight...)
				b = append(b, line[loc[0]:loc[1]]...)
				b = append(b, reset...)
			}
			start = loc[1]
		}
		b = append(b, line[start:]...)
	} else {
		b = append(b, line...)
	}
	b = append(b, '\n')
	_, err := o.data.Write(b)
	o.buffer = b
	o.last = number
	return err
}
