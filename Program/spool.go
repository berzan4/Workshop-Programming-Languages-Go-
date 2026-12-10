package main

import (
	"bufio"
	"bytes"
	"io"
	"os"
)

const spoolLimit = 1024 * 1024

type spool struct {
	buffer bytes.Buffer
	file   *os.File
	writer *bufio.Writer
}

func (s *spool) Write(p []byte) (int, error) {
	if s.file == nil && len(p) <= spoolLimit-s.buffer.Len() {
		return s.buffer.Write(p)
	}
	if s.file == nil {
		f, err := os.CreateTemp("", "searcher-*")
		if err != nil {
			return 0, err
		}
		s.file = f
		s.writer = bufio.NewWriterSize(f, 64*1024)
		if _, err := s.buffer.WriteTo(s.writer); err != nil {
			return 0, err
		}
		s.buffer = bytes.Buffer{}
	}
	return s.writer.Write(p)
}

func (s *spool) copyTo(w io.Writer) error {
	if s.file == nil {
		_, err := s.buffer.WriteTo(w)
		return err
	}
	if err := s.writer.Flush(); err != nil {
		return err
	}
	if _, err := s.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err := io.Copy(w, s.file)
	return err
}

func (s *spool) close() {
	if s.file != nil {
		s.file.Close()
		os.Remove(s.file.Name())
	}
}
