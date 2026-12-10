package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Accept explicit hidden paths and skip hidden descendants by default
// Do not follow symlinks discovered during traversal
func collectFiles(roots []string, hidden bool) ([]string, []error) {
	var paths []string
	var errs []error
	for _, root := range roots {
		info, err := os.Stat(root)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if info.Mode().IsRegular() {
			paths = append(paths, root)
			continue
		}
		if !info.IsDir() {
			continue
		}
		walkRoot := root
		if info, err := os.Lstat(root); err == nil && info.Mode()&os.ModeSymlink != 0 {
			resolved, err := filepath.EvalSymlinks(root)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			walkRoot = resolved
		}
		err = filepath.WalkDir(walkRoot, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				errs = append(errs, err)
				return nil
			}
			if path == walkRoot {
				return nil
			}
			if !hidden && strings.HasPrefix(entry.Name(), ".") {
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if entry.Type().IsRegular() {
				rel, err := filepath.Rel(walkRoot, path)
				if err != nil {
					errs = append(errs, err)
					return nil
				}
				paths = append(paths, strings.TrimRight(root, string(os.PathSeparator))+string(os.PathSeparator)+rel)
			}
			return nil
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	sort.Strings(paths)
	return paths, errs
}
