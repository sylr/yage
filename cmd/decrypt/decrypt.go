// Copyright 2021 Google LLC
// Copyright 2021 Sylvain Rabot
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file or at
// https://developers.google.com/open-source/licenses/bsd

package decrypt

import (
	"bufio"
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"

	"filippo.io/age"
	"filippo.io/age/armor"
	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"

	"sylr.dev/yage/v2/utils"
	yage "sylr.dev/yaml/age/v3"
)

var (
	outFlag              string
	passFlag             bool
	yamlFlag             bool
	yamlNoTagFlag        bool
	yamlDiscardNoTagFlag bool
	identityFlags        utils.IdentityFlags

	//go:embed examples.txt
	examples string
)

var DecryptCmd = cobra.Command{
	Use:               "decrypt",
	Aliases:           []string{"d", "dec", "decode"},
	Short:             "Decrypt AGE encrypted data",
	GroupID:           "age",
	SilenceUsage:      true,
	Args:              cobra.MaximumNArgs(1),
	PersistentPreRunE: Validate,
	RunE:              Run,
	Example:           examples,
}

func init() {
	DecryptCmd.PersistentFlags().BoolVarP(&passFlag, "passphrase", "p", false, "Use a passphrase")
	DecryptCmd.PersistentFlags().StringVarP(&outFlag, "output", "o", "", "Output to `FILE` (default stdout)")
	identityFlags.Register(DecryptCmd.PersistentFlags(), "Identity private key for decrypting")
	DecryptCmd.PersistentFlags().BoolVarP(&yamlFlag, "yaml", "y", false, "In-place yaml decrypting")
	DecryptCmd.PersistentFlags().BoolVar(&yamlNoTagFlag, "yaml-notag", false, "Strip !crypto/age tag from output")
	DecryptCmd.PersistentFlags().BoolVar(&yamlDiscardNoTagFlag, "yaml-discard-notag", false, "Do not honour NoTag YAML tag attribute")

	if err := cobra.MarkFlagFilename(DecryptCmd.PersistentFlags(), "identity"); err != nil {
		panic(err)
	}
}

func Validate(_ *cobra.Command, _ []string) error {
	if yamlNoTagFlag && yamlDiscardNoTagFlag {
		return fmt.Errorf("can't use --yaml-notag and --yaml-discard-notag simultaneously.")
	}
	return nil
}

func Run(_ *cobra.Command, args []string) error {
	var inputName string
	if len(args) > 0 {
		inputName = args[0]
	}

	if err := utils.CheckStdin(inputName, identityFlags.Files()); err != nil {
		return err
	}
	utils.WarnDuplicates(identityFlags.Files(), "identity file")

	files, err := utils.OpenFiles(inputName, outFlag, utils.FilesOptions{
		ArmoredInput: !yamlFlag,
		CheckOutput:  true,
	})
	if err != nil {
		return err
	}

	return files.Finish(run(files))
}

func run(files *utils.Files) error {
	identities, err := LoadIdentities(identityFlags, files.StdinInUse)
	if err != nil {
		return err
	}

	if yamlFlag {
		err = DecryptYAMLWith(identities, files.In, files.Out, yamlNoTagFlag, yamlDiscardNoTagFlag)
	} else {
		err = DecryptWith(identities, files.In, files.Out)
	}
	if err != nil {
		return err
	}
	identities.Warn()

	return nil
}

// LoadIdentities loads the identities selected by flags, in addition to the
// passphrase prompt and the default SSH keys.
func LoadIdentities(flags utils.IdentityFlags, stdinInUse bool) (*utils.Identities, error) {
	identities := []age.Identity{
		// If there is a scrypt recipient (it will have to be the only one)
		// this identity will be invoked.
		&utils.LazyScryptIdentity{Passphrase: utils.PassphrasePrompt},
	}

	utils.AddOpenSSHIdentities(&identities)

	ids, err := flags.Load(stdinInUse)
	if err != nil {
		return nil, err
	}
	identities = append(identities, ids...)

	var hints []string
	if len(flags) == 0 {
		hints = append(hints, "specify identities with -i/--identity or -j/--plugin to decrypt this file")
	}

	return utils.NewIdentities(identities, hints...)
}

func Decrypt(keys []string, in io.Reader, out io.Writer, stdinInUse bool) error {
	identities, err := LoadIdentities(utils.NewIdentityFlags(keys), stdinInUse)
	if err != nil {
		return err
	}
	if err := DecryptWith(identities, in, out); err != nil {
		return err
	}
	identities.Warn()

	return nil
}

// crlfMangledIntro and utf16MangledIntro are the intro lines of the age format
// after mangling by various versions of PowerShell redirection, truncated to
// the length of the correct intro line. See FiloSottile/age issue 290.
const crlfMangledIntro = "age-encryption.org/v1" + "\r"
const utf16MangledIntro = "\xff\xfe" + "a\x00g\x00e\x00-\x00e\x00n\x00c\x00r\x00y\x00p\x00"

// DecryptWith decrypts a plain or armored age file.
func DecryptWith(identities *utils.Identities, in io.Reader, out io.Writer) error {
	rr := bufio.NewReader(in)
	if intro, _ := rr.Peek(len(crlfMangledIntro)); string(intro) == crlfMangledIntro ||
		string(intro) == utf16MangledIntro {
		return utils.WithHints(errors.New("invalid header intro"),
			"it looks like this file was corrupted by PowerShell redirection",
			"consider using -o or -a to encrypt files in PowerShell")
	}

	const maxWhitespace = 1024
	start, _ := rr.Peek(maxWhitespace + len(armor.Header))
	if bytes.HasPrefix(bytes.TrimSpace(start), []byte(armor.Header)) {
		in = armor.NewReader(rr)
	} else {
		in = rr
	}

	r, err := age.Decrypt(in, identities)
	if err != nil {
		return err
	}

	_, err = io.Copy(out, r)
	return err
}

func DecryptYAML(keys []string, in io.Reader, out io.Writer, stdinInUse, noTag bool, discardNoTag bool) error {
	identities, err := LoadIdentities(utils.NewIdentityFlags(keys), stdinInUse)
	if err != nil {
		return err
	}
	if err := DecryptYAMLWith(identities, in, out, noTag, discardNoTag); err != nil {
		return err
	}
	identities.Warn()

	return nil
}

// DecryptYAMLWith decrypts the values of YAML documents in place.
func DecryptYAMLWith(identities *utils.Identities, in io.Reader, out io.Writer, noTag, discardNoTag bool) error {
	node := yaml.Node{}
	w := yage.Wrapper{
		Value:        &node,
		Identities:   []age.Identity{identities},
		ForceNoTag:   noTag,
		DiscardNoTag: discardNoTag,
	}

	decoder := yaml.NewDecoder(in)
	encoder := yaml.NewEncoder(out)
	encoder.SetIndent(2)
	encoder.CompactSeqIndent()

	for {
		if err := decoder.Decode(&w); err == io.EOF {
			break
		} else if err != nil {
			return fmt.Errorf("yaml decoding failed: %w", err)
		}

		if err := encoder.Encode(&w); err != nil {
			return fmt.Errorf("yaml encoding failed: %w", err)
		}
	}

	if err := encoder.Close(); err != nil {
		return fmt.Errorf("yaml encoding close failed: %w", err)
	}

	return nil
}
