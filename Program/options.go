package main

import (
	"fmt"
	"strconv"
	"strings"
)

type options struct {
	pattern                                    string
	paths                                      []string
	before, after                              int
	color, hidden, ignoreCase, noHeading, help bool
	workers                                    int
}

func helpText() string {
	text := `Usage: searcher [OPTIONS] PATTERN [PATH ...]

Recursively search UTF-8 text files for a regular expression.
If no path is specified, search the current directory.

Options:
  -A, --after-context N    Print N lines after each match
  -B, --before-context N   Print N lines before each match
  -C, --context N          Print N lines before and after each match
  -c, --color              Highlight matches using ANSI colors
  -h, --hidden             Search hidden files and directories
  -i, --ignore-case        Ignore case distinctions
      --no-heading         Print the filename on every output line
      --help               Print this help message
      --                   End option parsing
`
	if parallelEnabled {
		text += "      --workers N          Number of file-search workers (positive integer)\n"
	}
	return text
}

func parseOptions(args []string) (options, error) {
	opts := options{workers: defaultWorkers()}
	var positional []string
	endOptions := false
	// Separated and attached option values (-C 3, -C3, --context=3)
	value := func(i *int, attached string, present bool, name string) (int, error) {
		if !present {
			(*i)++
			if *i >= len(args) {
				return 0, fmt.Errorf("%s requires a number", name)
			}
			attached = args[*i]
		}
		n, err := strconv.Atoi(attached)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("%s requires a non-negative integer", name)
		}
		return n, nil
	}
	setContext := func(name byte, n int) {
		switch name {
		case 'A':
			opts.after = n
		case 'B':
			opts.before = n
		case 'C':
			opts.before, opts.after = n, n
		}
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if endOptions || arg == "-" || !strings.HasPrefix(arg, "-") {
			positional = append(positional, arg)
			continue
		}
		if arg == "--" {
			endOptions = true
			continue
		}
		if strings.HasPrefix(arg, "--") {
			name, attached, present := strings.Cut(arg, "=")
			switch name {
			case "--after-context", "--before-context", "--context", "--workers":
				if name == "--workers" && !parallelEnabled {
					return opts, fmt.Errorf("unknown option %s", name)
				}
				n, err := value(&i, attached, present, name)
				if err != nil {
					return opts, err
				}
				switch name {
				case "--after-context":
					setContext('A', n)
				case "--before-context":
					setContext('B', n)
				case "--context":
					setContext('C', n)
				case "--workers":
					if n < 1 {
						return opts, fmt.Errorf("--workers must be positive")
					}
					opts.workers = n
				}
			case "--color", "--hidden", "--ignore-case", "--no-heading", "--help":
				if present {
					return opts, fmt.Errorf("%s does not take a value", name)
				}
				switch name {
				case "--color":
					opts.color = true
				case "--hidden":
					opts.hidden = true
				case "--ignore-case":
					opts.ignoreCase = true
				case "--no-heading":
					opts.noHeading = true
				case "--help":
					opts.help = true
				}
			default:
				return opts, fmt.Errorf("unknown option %s", name)
			}
			continue
		}
		for j := 1; j < len(arg); j++ {
			switch arg[j] {
			case 'c':
				opts.color = true
			case 'h':
				opts.hidden = true
			case 'i':
				opts.ignoreCase = true
			case 'A', 'B', 'C':
				name := arg[j]
				attached := strings.TrimPrefix(arg[j+1:], "=")
				n, err := value(&i, attached, j+1 < len(arg), "-"+string(name))
				if err != nil {
					return opts, err
				}
				setContext(name, n)
				j = len(arg)
			default:
				return opts, fmt.Errorf("unknown option -%c", arg[j])
			}
		}
	}
	if opts.help {
		return opts, nil
	}
	if len(positional) == 0 {
		return opts, fmt.Errorf("missing search pattern")
	}
	opts.pattern = positional[0]
	opts.paths = positional[1:]
	if len(opts.paths) == 0 {
		opts.paths = []string{"."}
	}
	return opts, nil
}

func (o options) hasContext() bool { return o.before > 0 || o.after > 0 }
