// Copyright 2026 Sylvain Rabot
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file or at
// https://developers.google.com/open-source/licenses/bsd

package utils

import (
	"errors"
	"fmt"
	"slices"

	"filippo.io/age"
	"filippo.io/age/plugin"
	"github.com/spf13/pflag"
)

// IdentityFlag is a -i or -j flag.
type IdentityFlag struct {
	Plugin bool // whether Value is a plugin name, rather than a file
	Value  string
}

// IdentityFlags tracks -i and -j flags, preserving their relative order, so
// that "-j agent -i encrypted-fallback-keys.age" behaves as expected.
type IdentityFlags []IdentityFlag

// NewIdentityFlags returns the flags for a list of identity files.
func NewIdentityFlags(files []string) IdentityFlags {
	var f IdentityFlags
	for _, name := range files {
		f = append(f, IdentityFlag{Value: name})
	}
	return f
}

// Register defines the -i/--identity and -j/--plugin flags.
func (f *IdentityFlags) Register(flags *pflag.FlagSet, identityUsage string) {
	flags.VarP(&identityFlagValue{flags: f}, "identity", "i", identityUsage)
	flags.VarP(&identityFlagValue{flags: f, plugin: true}, "plugin", "j", "Data-less plugin `NAME` to use as identity")
}

// Files returns the values of the -i flags.
func (f IdentityFlags) Files() []string {
	var files []string
	for _, i := range f {
		if !i.Plugin {
			files = append(files, i.Value)
		}
	}
	return files
}

// Load parses the identity files and initializes the plugins.
func (f IdentityFlags) Load(stdinInUse bool) ([]age.Identity, error) {
	var identities []age.Identity
	for _, i := range f {
		if i.Plugin {
			id, err := plugin.NewIdentityWithoutData(i.Value, plugin.NewTerminalUI(Printf, Warningf))
			if err != nil {
				return nil, fmt.Errorf("error initializing plugin %q: %w", i.Value, err)
			}
			identities = append(identities, id)
			continue
		}
		ids, err := ParseIdentitiesFile(i.Value, stdinInUse)
		if err != nil {
			return nil, fmt.Errorf("error reading %q: %w", i.Value, err)
		}
		identities = append(identities, ids...)
	}
	return identities, nil
}

type identityFlagValue struct {
	flags  *IdentityFlags
	plugin bool
}

func (v *identityFlagValue) String() string { return "" }

func (v *identityFlagValue) Type() string { return "stringArray" }

func (v *identityFlagValue) Set(value string) error {
	*v.flags = append(*v.flags, IdentityFlag{Plugin: v.plugin, Value: value})
	return nil
}

// CheckStdin returns an error if the standard input is used for more than one
// of the input and the files.
func CheckStdin(input string, files ...[]string) error {
	uses := 0
	if isStdio(input) {
		uses++
	}
	for _, name := range slices.Concat(files...) {
		if name == "-" {
			uses++
		}
	}
	if uses > 1 {
		return errors.New("standard input is used for multiple purposes")
	}
	return nil
}

// Identities is an identity that tries a list of identities, and checks if what
// it decrypts is encrypted to post-quantum recipients.
type Identities struct {
	list               []age.Identity
	noMatchHints       []string
	required, warnings string

	// classic is the highest number of stanzas of each type found in a header.
	classic map[string]int
}

var _ age.Identity = (*Identities)(nil)

// NewIdentities returns an Identities configured by the AGE_PQC_REQUIRED and
// AGE_PQC_WARNINGS environment variables. The hints are added to the error
// returned if no identity matches.
func NewIdentities(identities []age.Identity, noMatchHints ...string) (*Identities, error) {
	required, warnings, err := pqcEnv()
	if err != nil {
		return nil, err
	}
	// Try native, non-interactive identities first, like age.Decrypt does.
	isNative := func(id age.Identity) bool {
		switch id.(type) {
		case *age.X25519Identity, *age.HybridIdentity, *age.ScryptIdentity:
			return true
		}
		return false
	}
	var native, others []age.Identity
	for _, id := range identities {
		if isNative(id) {
			native = append(native, id)
		} else {
			others = append(others, id)
		}
	}
	return &Identities{
		list:         append(native, others...),
		noMatchHints: noMatchHints,
		required:     required,
		warnings:     warnings,
		classic:      make(map[string]int),
	}, nil
}

func (i *Identities) Unwrap(stanzas []*age.Stanza) ([]byte, error) {
	count := make(map[string]int)
	noMatch := &age.NoIdentityMatchError{}
	for _, s := range stanzas {
		count[s.Type]++
		noMatch.StanzaTypes = append(noMatch.StanzaTypes, s.Type)
	}
	if notPQ := notPostQuantumStanzas(count); len(notPQ) > 0 && i.required == "YES" {
		return nil, WithHints(errors.New("refusing to decrypt data that is not encrypted to post-quantum recipients"),
			append(pqcHints(notPQ), pqcGuidance,
				"force anyway with AGE_PQC_REQUIRED=ALLOW_ONLY_DECRYPT")...)
	}

	for _, id := range i.list {
		fileKey, err := id.Unwrap(stanzas)
		if errors.Is(err, age.ErrIncorrectIdentity) {
			noMatch.Errors = append(noMatch.Errors, err)
			continue
		}
		if err != nil {
			return nil, withPluginHints(err)
		}
		for t, n := range count {
			i.classic[t] = max(i.classic[t], n)
		}
		return fileKey, nil
	}

	// age.Decrypt would replace an error matching age.ErrIncorrectIdentity, so
	// don't expose the ones in noMatch.
	return nil, &noMatchError{noMatch, WithHints(errors.New("no identity matched any of the recipients"), i.noMatchHints...)}
}

// Warn warns if what was decrypted is not encrypted to post-quantum recipients.
func (i *Identities) Warn() {
	pqcWarn(i.warnings, notPostQuantumStanzas(i.classic))
}

// noMatchError matches *age.NoIdentityMatchError, but not
// age.ErrIncorrectIdentity.
type noMatchError struct {
	noMatch *age.NoIdentityMatchError
	error
}

func (e *noMatchError) As(target any) bool {
	t, ok := target.(**age.NoIdentityMatchError)
	if ok {
		*t = e.noMatch
	}
	return ok
}
