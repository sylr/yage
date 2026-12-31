// Copyright 2021 Google LLC
// Copyright 2021 Sylvain Rabot
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file or at
// https://developers.google.com/open-source/licenses/bsd

package yage

import (
	"os"
	"runtime/debug"

	"github.com/spf13/cobra"

	"sylr.dev/yage/v2/cmd/decrypt"
	"sylr.dev/yage/v2/cmd/encrypt"
	"sylr.dev/yage/v2/cmd/rekey"
)

var Version string = "dev"

var (
	decryptFlag bool
	encryptFlag bool
)

var YAGECmd = cobra.Command{
	Use:           "yage",
	Short:         "yage, yaml+age",
	Version:       Version,
	SilenceErrors: false,
	SilenceUsage:  true,
	RunE:          RunE,
}

func init() {
	// Version is only set at link time by release builds, use what the go
	// command recorded otherwise.
	if info, ok := debug.ReadBuildInfo(); ok && Version == "dev" &&
		info.Main.Version != "" && info.Main.Version != "(devel)" {
		Version = info.Main.Version
		YAGECmd.Version = Version
	}

	YAGECmd.Flags().BoolVarP(&decryptFlag, "decrypt", "d", false, "decrypt data")
	YAGECmd.Flags().BoolVarP(&encryptFlag, "encrypt", "e", false, "encrypt data")

	if err := YAGECmd.Flags().MarkDeprecated("decrypt", "use `decrypt` sub-command instead"); err != nil {
		panic(err)
	}
	if err := YAGECmd.Flags().MarkDeprecated("encrypt", "use `encrypt` sub-command instead"); err != nil {
		panic(err)
	}

	YAGECmd.AddGroup(&cobra.Group{ID: "age", Title: "Commands:"})
	YAGECmd.AddCommand(&decrypt.DecryptCmd)
	YAGECmd.AddCommand(&encrypt.EncryptCmd)
	YAGECmd.AddCommand(&rekey.RekeyCmd)
}

func RunE(cmd *cobra.Command, args []string) error {
	if !decryptFlag && !encryptFlag {
		return cmd.Usage()
	}

	os.Exit(1)

	return nil
}
