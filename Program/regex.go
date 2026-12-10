package main

import (
	"regexp"
	"strings"
)

type matcher struct {
	re   *regexp.Regexp
	fast func([]byte) bool
}

func compileMatcher(pattern string, ignoreCase bool) (matcher, error) {
	pattern = unicodeClasses(pattern)
	if ignoreCase {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return matcher{}, err
	}
	return matcher{re: re, fast: matchFunction(re, pattern)}, nil
}

func unicodeClasses(pattern string) string {
	const word = `\p{L}\p{M}\p{Nl}\p{Nd}\p{Pc}\x{200C}\x{200D}`
	const space = `\t\n\v\f\r\x{0085}\p{Z}`
	var out strings.Builder
	inClass, quoted := false, false
	classFirst, classCaretAllowed := false, false
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c == '\\' && i+1 < len(pattern) {
			i++
			next := pattern[i]
			if quoted {
				out.WriteByte('\\')
				out.WriteByte(next)
				if next == 'E' {
					quoted = false
				}
				continue
			}
			if next == 'Q' && !inClass {
				quoted = true
			}
			var chars string
			negative := false
			switch next {
			case 'w':
				chars = word
			case 'W':
				chars, negative = word, true
			case 's':
				chars = space
			case 'S':
				chars, negative = space, true
			case 'd':
				chars = `\p{Nd}`
			case 'D':
				chars, negative = `\p{Nd}`, true
			}
			if chars != "" && (!inClass || !negative) {
				if !inClass {
					out.WriteByte('[')
					if negative {
						out.WriteByte('^')
					}
				}
				out.WriteString(chars)
				if !inClass {
					out.WriteByte(']')
				}
			} else {
				out.WriteByte('\\')
				out.WriteByte(next)
			}
			classFirst = false
			continue
		}
		if !quoted {
			if inClass && c == '[' && i+1 < len(pattern) && pattern[i+1] == ':' {
				// POSIX named class, e.g. [[:alpha:]\w]
				if end := strings.Index(pattern[i+2:], ":]"); end >= 0 {
					end += i + 4
					out.WriteString(pattern[i:end])
					i = end - 1
					classFirst = false
					continue
				}
			}
			if !inClass && c == '[' {
				inClass, classFirst, classCaretAllowed = true, true, true
				out.WriteByte(c)
				continue
			}
			if inClass && c == ']' && !classFirst {
				inClass = false
			}
			if inClass && classFirst && classCaretAllowed && c == '^' {
				classCaretAllowed = false
			} else {
				classFirst = false
			}
		}
		out.WriteByte(c)
	}
	return out.String()
}
