package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestLargeFileBlocks(t *testing.T) {
	root := t.TempDir()
	// Block boundaries, empty lines, long lines and missing final newline
	content := strings.Repeat(strings.Repeat("a", 1000)+"\n", 18000) + "needle 1\n\n" + strings.Repeat("b", blockSize+20) + " needle 2\nneedle 3"
	path := fixture(t, root, "large", content)
	for _, flags := range [][]string{{"--no-heading"}, {"--color"}, {"-C1"}, {"--no-heading", "-i"}} {
		one := append(append([]string{}, flags...), "--workers=1", "needle", path)
		four := append(append([]string{}, flags...), "--workers=4", "needle", path)
		c1, o1, e1 := invoke(t, one...)
		c4, o4, e4 := invoke(t, four...)
		if c1 != 0 || c4 != 0 || o1 != o4 || e1 != e4 {
			t.Fatalf("flags %v: sequential (%d,%d bytes,%q) parallel (%d,%d bytes,%q)", flags, c1, len(o1), e1, c4, len(o4), e4)
		}
		if !strings.Contains(o4, fmt.Sprintf("%d:", 18004)) {
			t.Fatal("incorrect final line number")
		}
	}
	binary := fixture(t, root, "binary", content+"\x00")
	c, o, e := invoke(t, "--workers=4", "needle", binary)
	if c != 1 || o != "" || e != "" {
		t.Fatalf("binary result: %d %d %q", c, len(o), e)
	}
}
