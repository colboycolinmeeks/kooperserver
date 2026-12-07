// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// CopyToClipboard puts text on the system clipboard, using the tool each
// system provides.
func CopyToClipboard(text string) error {
	args, err := ClipboardCommand(runtime.GOOS, os.Getenv("WAYLAND_DISPLAY") != "", exec.LookPath)
	if err != nil {
		return err
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

// ClipboardCommand picks the command that copies its input. lookPath
// reports whether a program is installed.
func ClipboardCommand(goos string, wayland bool, lookPath func(string) (string, error)) ([]string, error) {
	switch goos {
	case "darwin":
		return []string{"pbcopy"}, nil
	case "windows":
		return []string{"clip.exe"}, nil
	}
	candidates := [][]string{
		{"xclip", "-selection", "clipboard"},
		{"xsel", "--clipboard", "--input"},
	}
	if wayland {
		candidates = append([][]string{{"wl-copy"}}, candidates...)
	}
	for _, c := range candidates {
		if _, err := lookPath(c[0]); err == nil {
			return c, nil
		}
	}
	return nil, errors.New("no clipboard tool found: install wl-clipboard, xclip or xsel")
}
