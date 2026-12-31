// Copyright 2019 The age Authors. All rights reserved.
// Copyright 2026 Sylvain Rabot
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file or at
// https://developers.google.com/open-source/licenses/bsd

package utils

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"unicode"
	"unicode/utf8"
)

// FilesOptions configures OpenFiles.
type FilesOptions struct {
	// ArmoredInput is set if an input typed in a terminal ends at the armor
	// footer.
	ArmoredInput bool
	// BinaryOutput is set if the output is known to be binary.
	BinaryOutput bool
	// CheckOutput is set if the output might be binary, and has to be checked
	// before it is sent to a terminal.
	CheckOutput bool
}

// Files are the input and output of a command.
type Files struct {
	In         io.Reader
	Out        io.Writer
	StdinInUse bool

	opts    FilesOptions
	input   *os.File
	output  io.WriteCloser
	tty     *bytes.Buffer
	outName string
}

// OpenFiles opens the input, and prepares the output, which is only created
// once something is written to it. An empty name or "-" stand for the standard
// input and output.
func OpenFiles(inName, outName string, opts FilesOptions) (*Files, error) {
	f := &Files{In: os.Stdin, Out: os.Stdout, opts: opts, outName: outName}

	toFile := outName != "" && outName != "-"
	if toFile {
		// Existing files are never overwritten. In particular, this prevents
		// the output from being one of the files that are read.
		if _, err := os.Stat(outName); err == nil {
			return nil, fmt.Errorf("output file %q exists", outName)
		}
		f.output = NewLazyOpener(outName, false)
		f.Out = f.output
	} else if IsTerminal(os.Stdout) {
		if opts.BinaryOutput && outName != "-" {
			return nil, WithHints(errors.New("refusing to output binary to the terminal"),
				"did you mean to use -a/--armor?", `force anyway with "-o -"`)
		}
		// Buffer the output if it has to be checked, or if the input comes from
		// a TTY too, so that it doesn't get in the way of typing the input.
		if (opts.CheckOutput && outName != "-") || (isStdio(inName) && IsTerminal(os.Stdin)) {
			f.tty = &bytes.Buffer{}
			f.Out = f.tty
		}
	}

	if !isStdio(inName) {
		in, err := os.Open(inName)
		if err != nil {
			return nil, fmt.Errorf("failed to open input file %q: %w", inName, err)
		}
		f.input, f.In = in, in
		return f, nil
	}

	f.StdinInUse = true
	if opts.ArmoredInput && IsTerminal(os.Stdin) {
		// Buffer up to the END line so that a password prompt or the output
		// don't get in the way of typing the input.
		in, err := bufferArmoredInput(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("failed to buffer terminal input: %w", err)
		}
		f.In = in
	}
	return f, nil
}

func isStdio(name string) bool { return name == "" || name == "-" }

// Finish closes the files, and flushes the output if err, the result of the
// command, is nil. It returns err, or else any error it encounters.
func (f *Files) Finish(err error) error {
	if f.input != nil {
		defer f.input.Close()
	}
	if f.output != nil {
		if err == nil {
			// Create the output file even if it is empty.
			_, err = f.Out.Write(nil)
		}
		if cerr := f.output.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("failed to close output file %q: %w", f.outName, cerr)
		}
	}
	if err != nil || f.tty == nil {
		return err
	}
	if f.opts.CheckOutput && f.outName != "-" && !isPrintable(f.tty.Bytes()) {
		return WithHints(errors.New("refusing to output binary to the terminal"),
			`force anyway with "-o -"`)
	}
	_, err = io.Copy(os.Stdout, f.tty)
	return err
}

func isPrintable(b []byte) bool {
	return utf8.Valid(b) && !bytes.ContainsFunc(b, func(r rune) bool {
		return r != '\n' && r != '\r' && r != '\t' && unicode.IsControl(r)
	})
}
