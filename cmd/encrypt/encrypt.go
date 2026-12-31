// Copyright 2021 Google LLC
// Copyright 2021 Sylvain Rabot
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file or at
// https://developers.google.com/open-source/licenses/bsd

package encrypt

import (
	_ "embed"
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
	outFlag                        string
	armorFlag                      bool
	passFlag                       bool
	yamlFlag, yamlDiscardNotagFlag bool
	recipientFlags                 []string
	recipientFileFlags             []string
	identityFlags                  utils.IdentityFlags

	//go:embed examples.txt
	examples string
)

var EncryptCmd = cobra.Command{
	Use:               "encrypt",
	Aliases:           []string{"e", "enc", "encode"},
	Short:             "Encrypt data with AGE",
	GroupID:           "age",
	SilenceUsage:      true,
	Args:              cobra.MaximumNArgs(1),
	PersistentPreRunE: Validate,
	RunE:              Run,
	Example:           examples,
}

func init() {
	EncryptCmd.PersistentFlags().BoolVarP(&passFlag, "passphrase", "p", false, "Use a passphrase")
	EncryptCmd.PersistentFlags().StringVarP(&outFlag, "output", "o", "", "Output to `FILE` (default stdout)")
	EncryptCmd.PersistentFlags().BoolVarP(&armorFlag, "armor", "a", false, "Generate an armored file")
	EncryptCmd.PersistentFlags().StringArrayVarP(&recipientFlags, "recipient", "r", []string{}, "Recipient public key")
	EncryptCmd.PersistentFlags().StringArrayVarP(&recipientFileFlags, "recipient-file", "R", []string{}, "Recipient public key file")
	identityFlags.Register(EncryptCmd.PersistentFlags(), "Identity private key (used to derive public key which will be added as recipient)")
	EncryptCmd.PersistentFlags().BoolVarP(&yamlFlag, "yaml", "y", false, "In-place yaml encrypting")
	EncryptCmd.PersistentFlags().BoolVar(&yamlDiscardNotagFlag, "yaml-discard-notag", false, "Do not honour NoTag YAML tag attribute")

	if err := cobra.MarkFlagFilename(EncryptCmd.PersistentFlags(), "recipient"); err != nil {
		panic(err)
	}
	if err := cobra.MarkFlagFilename(EncryptCmd.PersistentFlags(), "recipient-file"); err != nil {
		panic(err)
	}
	if err := cobra.MarkFlagFilename(EncryptCmd.PersistentFlags(), "identity"); err != nil {
		panic(err)
	}
}

func Validate(_ *cobra.Command, _ []string) error {
	if len(recipientFlags)+len(recipientFileFlags)+len(identityFlags) == 0 && !passFlag {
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
	if len(identityFlags) > 0 && passFlag {
		//lint:ignore ST1005 error is displayed by the CLI
		return fmt.Errorf("-p/--passphrase can't be combined with -i/--identity and -j/--plugin.")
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

	if err := utils.CheckStdin(inputName, identityFlags.Files(), recipientFileFlags); err != nil {
		return err
	}
	utils.WarnDuplicates(identityFlags.Files(), "identity file")
	utils.WarnDuplicates(recipientFlags, "recipient")
	utils.WarnDuplicates(recipientFileFlags, "recipient file")

	files, err := utils.OpenFiles(inputName, outFlag, utils.FilesOptions{BinaryOutput: !armorFlag})
	if err != nil {
		return err
	}

	return files.Finish(run(files))
}

func run(files *utils.Files) error {
	if passFlag {
		pass, err := utils.PassphrasePromptForEncryption()
		if err != nil {
			return err
		}
		return EncryptPass(pass, files.In, files.Out, armorFlag, yamlFlag)
	}

	return encryptKeys(recipientFlags, recipientFileFlags, identityFlags, files.In, files.Out, armorFlag, files.StdinInUse, yamlFlag)
}

func EncryptKeys(keys, files, identities []string, in io.Reader, out io.Writer, armor bool, stdinInUse, yaml bool) error {
	return encryptKeys(keys, files, utils.NewIdentityFlags(identities), in, out, armor, stdinInUse, yaml)
}

func encryptKeys(keys, files []string, identities utils.IdentityFlags, in io.Reader, out io.Writer, armor bool, stdinInUse, yaml bool) error {
	var recipients []age.Recipient

	for _, key := range keys {
		r, err := utils.ParseRecipient(key)
		if err, ok := err.(utils.GitHubRecipientError); ok {
			return utils.WithHints(err, "instead, use recipient files like",
				"    curl -O https://github.com/"+err.Username()+".keys",
				"    yage encrypt -R "+err.Username()+".keys")
		}
		if err != nil {
			return err
		}

		recipients = append(recipients, r)
	}

	for _, name := range files {
		recs, err := utils.ParseRecipientsFile(name, stdinInUse)
		if err != nil {
			return fmt.Errorf("failed to parse recipient file %q: %w", name, err)
		}

		recipients = append(recipients, recs...)
	}

	ids, err := identities.Load(stdinInUse)
	if err != nil {
		return err
	}
	r, err := utils.IdentitiesToRecipients(ids)
	if err != nil {
		return fmt.Errorf("failed to get the recipients of the identities: %w", err)
	}
	recipients = append(recipients, r...)

	if yaml {
		return EncryptYAML(recipients, in, out)
	}

	return Encrypt(recipients, in, out, armor)
}

func EncryptPass(pass string, in io.Reader, out io.Writer, armor bool, yaml bool) error {
	r, err := age.NewScryptRecipient(pass)
	if err != nil {
		return err
	}

	if yaml {
		return EncryptYAML([]age.Recipient{r}, in, out)
	}

	return Encrypt([]age.Recipient{r}, in, out, armor)
}

func Encrypt(recipients []age.Recipient, in io.Reader, out io.Writer, withArmor bool) error {
	checked, err := utils.NewRecipients(recipients)
	if err != nil {
		return err
	}

	var armorWriter io.WriteCloser
	if withArmor {
		armorWriter = armor.NewWriter(out)
		out = armorWriter
	}

	w, err := age.Encrypt(out, checked.List()...)
	if err != nil {
		return err
	}
	checked.Warn()

	if _, err := io.Copy(w, in); err != nil {
		return err
	}

	if err := w.Close(); err != nil {
		return err
	}

	if armorWriter != nil {
		return armorWriter.Close()
	}

	return nil
}

func EncryptYAML(recipients []age.Recipient, in io.Reader, out io.Writer) error {
	checked, err := utils.NewRecipients(recipients)
	if err != nil {
		return err
	}

	node := yaml.Node{}
	w := yage.Wrapper{Value: &node, Recipients: checked.List(), NoDecrypt: true}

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
	checked.Warn()

	return nil
}
