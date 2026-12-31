// Copyright 2022 The age Authors. All rights reserved.
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file or at
// https://developers.google.com/open-source/licenses/bsd

package utils

import (
	"os"

	"golang.org/x/sys/windows"
)

func init() {
	// Some instances of the Windows Console (e.g., cmd.exe and Windows
	// PowerShell) do not have virtual terminal processing enabled, which is
	// necessary to make terminal escape sequences work.
	enableVirtualTerminalProcessing = func(out *os.File) error {
		var mode uint32
		if err := windows.GetConsoleMode(windows.Handle(out.Fd()), &mode); err != nil {
			return err
		}
		mode |= windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
		return windows.SetConsoleMode(windows.Handle(out.Fd()), mode)
	}
}
