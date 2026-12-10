package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t testing.TB, root, name, content string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func invoke(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, stderr bytes.Buffer
	code := run(args, &out, &stderr)
	return code, out.String(), stderr.String()
}

func TestSearchOutput(t *testing.T) {
	root := t.TempDir()
	a := fixture(t, root, "a.txt", "before\nmatch 1\nbetween\nmatch 2\nafter\nunused\nunused\nmatch 3\nend")
	b := fixture(t, root, "sub/b.txt", "match 4\n")
	hidden := fixture(t, root, ".hidden/c.txt", "match hidden\n")
	fixture(t, root, ".gitignore", "a.txt\n")
	fixture(t, root, "binary.txt", "match before NUL\n\x00binary\n")
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"heading", []string{"match", root}, a + "\n2:match 1\n4:match 2\n8:match 3\n\n" + b + "\n1:match 4\n"},
		{"no heading", []string{"--no-heading", "match", root}, a + ":2:match 1\n" + a + ":4:match 2\n" + a + ":8:match 3\n" + b + ":1:match 4\n"},
		{"hidden", []string{"-h", "match", root}, hidden + "\n1:match hidden\n\n" + a + "\n2:match 1\n4:match 2\n8:match 3\n\n" + b + "\n1:match 4\n"},
		{"context", []string{"-C", "1", "match", a}, a + "\n1-before\n2:match 1\n3-between\n4:match 2\n5-after\n--\n7-unused\n8:match 3\n9-end\n"},
		{"separate context", []string{"--before-context=1", "-A0", "match", a}, a + "\n1-before\n2:match 1\n3-between\n4:match 2\n--\n7-unused\n8:match 3\n"},
		{"context across files", []string{"--no-heading", "-C1", "match", b, a}, a + "-1-before\n" + a + ":2:match 1\n" + a + "-3-between\n" + a + ":4:match 2\n" + a + "-5-after\n--\n" + a + "-7-unused\n" + a + ":8:match 3\n" + a + "-9-end\n--\n" + b + ":1:match 4\n"},
		{"color", []string{"-ic", "MATCH", b}, b + "\n1:" + highlight + "match" + reset + " 4\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, err := invoke(t, tt.args...)
			if code != 0 || err != "" || out != tt.want {
				t.Fatalf("code=%d stderr=%q\n got %q\nwant %q", code, err, out, tt.want)
			}
		})
	}
}

func TestUnicodeAndLongLines(t *testing.T) {
	path := fixture(t, t.TempDir(), "text", "Éclair\u00a0Holmes\u2003世界\n"+strings.Repeat("a", 200000)+" needle\n")
	code, out, err := invoke(t, `\w+\s+Holmes\s+\w+|needle`, path)
	if code != 0 || err != "" || !strings.Contains(out, "1:Éclair\u00a0Holmes\u2003世界") || !strings.Contains(out, "2:"+strings.Repeat("a", 200000)+" needle") {
		t.Fatalf("code=%d stderr=%q length=%d", code, err, len(out))
	}
}

func TestExitCodesAndHelp(t *testing.T) {
	path := fixture(t, t.TempDir(), "text", "nothing\n")
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"--help"}, 0}, {nil, 2}, {[]string{"[", path}, 2}, {[]string{"-C-1", "x", path}, 2}, {[]string{"missing", path}, 1}, {[]string{"x", path + "-missing"}, 2},
	} {
		code, _, _ := invoke(t, tc.args...)
		if code != tc.code {
			t.Errorf("%v: got %d want %d", tc.args, code, tc.code)
		}
	}
}

func TestSpillAndBinary(t *testing.T) {
	root := t.TempDir()
	line := strings.Repeat("match ", 1000) + "\n"
	a := fixture(t, root, "a", strings.Repeat(line, 200))
	fixture(t, root, "b", strings.Repeat(line, 200)+"\x00")
	code, out, err := invoke(t, "match", root)
	if code != 0 || err != "" || !strings.HasPrefix(out, a+"\n1:") || strings.Count(out, "\n") != 201 {
		t.Fatalf("code=%d stderr=%q lines=%d", code, err, strings.Count(out, "\n"))
	}
}

func TestMatcher(t *testing.T) {
	for _, pattern := range []string{`abc`, `^abc`, `abc$`, `a?bc`, `abc|def`, `(?i)abc`, `\w+`, `[[:alpha:]\w]`, `\Q\w\E`, `\x{FFFD}`, `a(bc)+`, `\d+`, `\s`, `\S`, `[^\w]`} {
		m, err := compileMatcher(pattern, false)
		if err != nil {
			t.Fatalf("%s: %v", pattern, err)
		}
		for _, line := range []string{"", "abc", "AbC", "abcdef", "def", "xbc", "é", "世界", "\u00a0", "\xff", "\uFFFD", `\w`, "12"} {
			if m.fast([]byte(line)) != m.re.MatchString(line) {
				t.Errorf("%q on %q: fast path differs", pattern, line)
			}
		}
	}
}

func BenchmarkSearch(b *testing.B) {
	root := b.TempDir()
	for i := 0; i < 32; i++ {
		fixture(b, root, fmt.Sprintf("%03d.txt", i), strings.Repeat("Some ordinary text with a little content.\n", 2000)+"needle\n")
	}
	opts := options{workers: defaultWorkers()}
	paths, errs := collectFiles([]string{root}, false)
	if len(errs) > 0 {
		b.Fatal(errs)
	}
	m, err := compileMatcher("needle", false)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		processFiles(paths, opts, m, func(r fileResult) {
			if r.err != nil {
				b.Error(r.err)
			}
			if r.data != nil {
				r.data.close()
			}
		})
	}
}
