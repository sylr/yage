// Copyright 2021 Google LLC
// Copyright 2021 Sylvain Rabot
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file or at
// https://developers.google.com/open-source/licenses/bsd

package rekey

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"

	"filippo.io/age"
	"github.com/spf13/cobra"

	"sylr.dev/yage/v2/cmd/decrypt"
	"sylr.dev/yage/v2/cmd/encrypt"
	"sylr.dev/yage/v2/utils"
)

var (
	outFlag                string
	armorFlag              bool
	passFlag               bool
	yamlFlag               bool
	yamlDiscardNotagFlag   bool
	recipientFlags         []string
	recipientFileFlags     []string
	recipientIdentityFlags []string
	identityFlags          utils.IdentityFlags

	//go:embed examples.txt
	examples string
)

var RekeyCmd = cobra.Command{
	Use:               "rekey",
	Short:             "Re-encrypt data with new set of recipients",
	GroupID:           "age",
	SilenceUsage:      true,
	Args:              cobra.MaximumNArgs(1),
	PersistentPreRunE: Validate,
	RunE:              Run,
	Example:           examples,
}

func init() {
	RekeyCmd.PersistentFlags().BoolVarP(&passFlag, "passphrase", "p", false, "Use a passphrase")
	RekeyCmd.PersistentFlags().StringVarP(&outFlag, "output", "o", "", "Output to `FILE` (default stdout)")
	RekeyCmd.PersistentFlags().BoolVarP(&armorFlag, "armor", "a", false, "Generate an armored file")
	RekeyCmd.PersistentFlags().StringArrayVarP(&recipientFlags, "recipient", "r", []string{}, "Recipient public keys")
	RekeyCmd.PersistentFlags().StringArrayVarP(&recipientFileFlags, "recipient-file", "R", []string{}, "Recipient public key file")
	RekeyCmd.PersistentFlags().StringArrayVar(&recipientIdentityFlags, "recipient-identity", []string{}, "Recipient identity private key (used to derive public key which will be added as recipient)")
	identityFlags.Register(RekeyCmd.PersistentFlags(), "Identity private key (used for decrypting)")
	RekeyCmd.PersistentFlags().BoolVarP(&yamlFlag, "yaml", "y", false, "In-place yaml encrypting/decrypting")
	RekeyCmd.PersistentFlags().BoolVar(&yamlDiscardNotagFlag, "yaml-discard-notag", false, "Do not honour NoTag YAML tag attribute")

	RekeyCmd.InitDefaultCompletionCmd()

	if err := cobra.MarkFlagFilename(RekeyCmd.PersistentFlags(), "identity"); err != nil {
		panic(err)
	}
	if err := cobra.MarkFlagFilename(RekeyCmd.PersistentFlags(), "recipient"); err != nil {
		panic(err)
	}
	if err := cobra.MarkFlagFilename(RekeyCmd.PersistentFlags(), "recipient-file"); err != nil {
		panic(err)
	}
	if err := cobra.MarkFlagFilename(RekeyCmd.PersistentFlags(), "recipient-identity"); err != nil {
		panic(err)
	}
}

func Validate(_ *cobra.Command, _ []string) error {
	if len(recipientFlags)+len(recipientFileFlags)+len(recipientIdentityFlags) == 0 && !passFlag {
		return fmt.Errorf("missing recipients.\n" +
			"Did you forget to specify -r/--recipient, -R/--recipient-file or -p/--passphrase?")
	}
	if len(recipientFlags) > 0 && passFlag {
		//lint:ignore ST1005 error is displayed by the CLI
		return fmt.Errorf("-p/--passphrase can't be combined with -r/--recipient.")
	}
	if len(recipientFileFlags) > 0 && passFlag {
		//lint:ignore ST1005 error is displayed by the CLI
		return fmt.Errorf("-p/--passphrase can't be combined with -R/--recipient-file.")
	}
	if len(recipientIdentityFlags) > 0 && passFlag {
		//lint:ignore ST1005 error is displayed by the CLI
		return fmt.Errorf("-p/--passphrase can't be combined with --recipient-identity.")
	}
	if yamlFlag {
		armorFlag = true
	}

	return nil
}

func Run(_ *cobra.Command, args []string) error {
	var inputName string
	if len(args) > 0 {
		inputName = args[0]
	}

	if err := utils.CheckStdin(inputName, identityFlags.Files(), recipientFileFlags, recipientIdentityFlags); err != nil {
		return err
	}
	utils.WarnDuplicates(identityFlags.Files(), "identity file")
	utils.WarnDuplicates(recipientFlags, "recipient")
	utils.WarnDuplicates(recipientFileFlags, "recipient file")
	utils.WarnDuplicates(recipientIdentityFlags, "recipient identity file")

	files, err := utils.OpenFiles(inputName, outFlag, utils.FilesOptions{
		ArmoredInput: !yamlFlag,
		BinaryOutput: !armorFlag,
	})
	if err != nil {
		return err
	}

	return files.Finish(run(files))
}

func run(files *utils.Files) error {
	identities, err := decrypt.LoadIdentities(identityFlags, files.StdinInUse)
	if err != nil {
		return err
	}

	// Only the recipients of the output are worth a warning, so the ones of the
	// input are not reported.
	buf := &bytes.Buffer{}
	if yamlFlag {
		err = decrypt.DecryptYAMLWith(identities, files.In, buf, false, true)
	} else {
		err = decrypt.DecryptWith(identities, files.In, buf)
	}
	if err != nil {
		return err
	}

	if passFlag {
		pass, err := utils.PassphrasePromptForEncryption()
		if err != nil {
			return err
		}
		return EncryptPass(pass, buf, files.Out, armorFlag, yamlFlag)
	}

	return EncryptKeys(recipientFlags, recipientFileFlags, recipientIdentityFlags, buf, files.Out, armorFlag, files.StdinInUse, yamlFlag)
}

func EncryptKeys(keys, files, identities []string, in io.Reader, out io.Writer, armor bool, stdinInUse, yaml bool) error {
	return encrypt.EncryptKeys(keys, files, identities, in, out, armor, stdinInUse, yaml)
}

func EncryptPass(pass string, in io.Reader, out io.Writer, armor bool, yaml bool) error {
	return encrypt.EncryptPass(pass, in, out, armor, yaml)
}

func Encrypt(recipients []age.Recipient, in io.Reader, out io.Writer, withArmor bool) error {
	return encrypt.Encrypt(recipients, in, out, withArmor)
}

func EncryptYAML(recipients []age.Recipient, in io.Reader, out io.Writer) error {
	return encrypt.EncryptYAML(recipients, in, out)
}
