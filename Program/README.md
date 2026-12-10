# Searcher

Recursive regex search in Go, developed for the Workshop: Programming Languages.
Targets Linux and ANSI-compatible terminals. Requires Go 1.23 or newer; no external dependencies.

## Build and usage

```sh
go build -o searcher .
./searcher --help
./searcher 'PM_RESUME' /path/to/linux
./searcher --no-heading -i -C 3 'Sherlock Holmes' /path/to/subtitles.txt
```

```
searcher [OPTIONS] PATTERN [PATH ...]
-A, --after-context N    Lines after each match
-B, --before-context N   Lines before each match
-C, --context N          Lines before and after each match
-c, --color              Highlight matches
-h, --hidden             Include hidden files and directories
-i, --ignore-case        Case-insensitive search
    --no-heading         Print filename on each output line
    --workers N          Number of workers
    --help               Show usage
    --                   End option parsing
```

Context options also accept attached values (`-C3`, `--context=3`). The default path is `.`. Exit codes: `0` for matches or help, `1` for no matches, `2` for errors.

## Search behaviour

- Results sorted by filename and line number
- Overlapping context merged; omitted lines marked by `--`
- ANSI highlighting of matched text with `--color`
- Hidden descendants skipped unless requested; explicitly named paths searched
- No `.gitignore` filtering; discovered symlinks and special files skipped
- UTF-8 input; files containing NUL bytes excluded
- Go `regexp` syntax with Unicode expansions for common shorthand classes

## Implementation

- Bounded worker pool with ordered result collection
- Parallel newline-aligned blocks for standalone files of at least 16 MiB without context
- Streaming search for context lines and smaller files
- Reusable read buffers, literal matching and mandatory-literal prefilters
- Buffered output; large result sets spooled to temporary files

The default worker count is `min(GOMAXPROCS, 16)`. File workers are capped at 256, block workers at 16. Use `--workers 1` for single-worker execution.

### Limitations

Binary detection is based on NUL bytes, not a general file-type detector. Other encodings are unsupported. Regex compatibility with grep and ripgrep is not exact: backreferences and lookaround are unsupported; word boundaries and negative shorthand classes inside bracket classes retain Go semantics. Temporary output requires sufficient disk space; memory use depends in part on line length and context size. Large-file context searches are sequential within each file.

## Tests

```sh
go test ./...
go test -race ./...
go vet ./...
```

Course test suite (requires ripgrep and the separate test dataset):

```sh
python3 /path/to/test.py --ripgrep --data-dir /path/to/test_data ./searcher
```

The dataset directory must contain `linux/` and `subtitles.txt`. Use `-v` for differences or `-t linux` to run a subset. The course script has been checked against synthetic substitute data; results on the official dataset remain to be verified.

## Benchmarking

```sh
go test -run '^$' -bench=. -benchmem -count=5
go test -run '^$' -bench=BenchmarkSearch -cpuprofile=cpu.prof -memprofile=mem.prof
go tool pprof -top cpu.prof
```

The included benchmark uses synthetic files. For comparisons on real data, use the same hardware, input, pattern, flags and output redirection. Measure correctness separately from runtime.
