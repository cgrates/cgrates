// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package migrator

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cgrates/cgrates/config"
)

// FormatJson formats all the .json files from a folder and its subfolders
func FormatJson(cfgDir string) (err error) {
	var jsonFilesFound bool
	if err = filepath.Walk(cfgDir, func(path string, info os.FileInfo, err error) (werr error) {
		if err != nil {
			return err
		}
		if !info.IsDir() || config.IsHidden(info.Name()) {
			return
		}
		var cfgFiles []string
		if cfgFiles, werr = filepath.Glob(filepath.Join(path, "*.json")); werr != nil {
			return
		}
		if cfgFiles == nil {
			return
		}
		jsonFilesFound = true
		for _, jsonFilePath := range cfgFiles {
			if werr = formatJsonFile(jsonFilePath, info.Mode().Perm()); werr != nil {
				return
			}
		}
		return
	}); err != nil {
		return
	}
	if !jsonFilesFound {
		return fmt.Errorf("no config file found on path %s", cfgDir)
	}
	return
}

// formatJsonFile formats one file and saves it only if something changed
func formatJsonFile(path string, perm os.FileMode) (err error) {
	var data []byte
	if data, err = os.ReadFile(path); err != nil {
		return
	}
	formatted := formatJsonData(data)
	if bytes.Equal(data, formatted) {
		return
	}
	return os.WriteFile(path, formatted, perm)
}

// formatJsonData inserts one tab on each line for every open bracket
// and leaves only one new line at the end of the file
func formatJsonData(data []byte) []byte {
	if len(bytes.TrimSpace(data)) == 0 {
		return data
	}
	var formatted strings.Builder
	depth := 0
	for _, line := range strings.Split(formatText(string(data)), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			tabs := depth
			if line[0] == '}' || line[0] == ']' {
				tabs--
			}
			line = strings.Repeat("\t", max(tabs, 0)) + line
		}
		formatted.WriteString(line + "\n")
		depth = max(depth+lineDepth(line), 0)
	}
	return []byte(strings.TrimRight(formatted.String(), "\n") + "\n")
}

// formatText moves a closing bracket to a new line if it comes after another one, "}}," becomes "}" and "},"
// brackets that are opened and closed on the same line stay as they are, ex: [{"connIDs": ["*internal"]}]
// it also replaces multiple spaces with only one
// strings and // comments are not changed
func formatText(text string) string {
	var result strings.Builder
	var prevChar byte
	openOnLine := 0
	for i := 0; i < len(text); {
		char, nextIndex := text[i], i+1
		switch {
		case char == '\n':
			openOnLine = 0
		case char == '"':
			nextIndex = stringEnd(text, i)
		case char == '{' || char == '[':
			openOnLine++
		case char == '}' || char == ']':
			if openOnLine > 0 {
				openOnLine--
			} else if prevChar == '}' || prevChar == ']' {
				result.WriteByte('\n')
			}
		case char == '/' && nextIs(text, i, '/'):
			for nextIndex < len(text) && text[nextIndex] != '\n' {
				nextIndex++
			}
		case char == ' ' || char == '\t':
			if !nextIs(text, i, ' ') && !nextIs(text, i, '\t') {
				result.WriteByte(' ')
			}
			i++
			continue
		}
		prevChar = char
		result.WriteString(text[i:nextIndex])
		i = nextIndex
	}
	return result.String()
}

// lineDepth returns the opened minus the closed brackets of a line, to keep track of the depth
func lineDepth(line string) (depthChange int) {
	for i := 0; i < len(line); {
		nextIndex := i + 1
		switch char := line[i]; {
		case char == '"':
			nextIndex = stringEnd(line, i)
		case char == '/' && nextIs(line, i, '/'):
			return
		case char == '{' || char == '[':
			depthChange++
		case char == '}' || char == ']':
			depthChange--
		}
		i = nextIndex
	}
	return
}

// stringEnd returns the index right after the closing quote of a string
func stringEnd(text string, index int) int {
	for i := index + 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(text)
}

// nextIs checks if the next character is the expected one
func nextIs(text string, index int, expected byte) bool {
	return index+1 < len(text) && text[index+1] == expected
}
