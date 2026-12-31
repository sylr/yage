// Copyright 2026 The age Authors. All rights reserved.
// Copyright 2026 Sylvain Rabot
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file or at
// https://developers.google.com/open-source/licenses/bsd

package utils

// This file is adapted from filippo.io/age/cmd/age. age inspects the header of
// the one file it processes, while YAML documents hold any number of encrypted
// values, so here the checks are done by wrapping recipients and identities.

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"filippo.io/age/plugin"
	"filippo.io/age/tag"
	"golang.org/x/crypto/ssh"
)

const pqcGuidance = "see https://age-encryption.org/pq-warning for further guidance"

func pqcEnv() (required, warnings string, err error) {
	required = cmp.Or(os.Getenv("AGE_PQC_REQUIRED"), "ALLOW_INSECURE")
	switch required {
	case "YES", "ALLOW_ONLY_DECRYPT", "ALLOW_INSECURE":
	default:
		return "", "", WithHints(fmt.Errorf("invalid AGE_PQC_REQUIRED value %q", required),
			"the valid values are YES, ALLOW_ONLY_DECRYPT, and ALLOW_INSECURE")
	}
	warnings = os.Getenv("AGE_PQC_WARNINGS")
	switch warnings {
	case "", "VERBOSE", "SILENCE_I_KNOW_ITS_NOT_SAFE":
	default:
		return "", "", WithHints(fmt.Errorf("invalid AGE_PQC_WARNINGS value %q", warnings),
			"the valid values are VERBOSE and SILENCE_I_KNOW_ITS_NOT_SAFE")
	}
	return required, warnings, nil
}

// notPostQuantum is an entry in the list of recipients that are not
// post-quantum, which is printed in warnings and errors.
type notPostQuantum struct {
	desc      string // the recipient or, when decrypting, how many of what kind
	count     int    // the number of recipients desc stands for
	algorithm string // "ECC", "RSA", "ECC or RSA", or "" if not known
}

// Recipients are recipients that are checked for being post-quantum. That is
// only known once they are used, through the "postquantum" label.
type Recipients struct {
	wrapped  []*recipientWrapper
	warnings string
}

// NewRecipients wraps recipients according to the AGE_PQC_REQUIRED and
// AGE_PQC_WARNINGS environment variables.
func NewRecipients(recipients []age.Recipient) (*Recipients, error) {
	required, warnings, err := pqcEnv()
	if err != nil {
		return nil, err
	}
	rs := &Recipients{warnings: warnings}
	for _, r := range recipients {
		rs.wrapped = append(rs.wrapped, &recipientWrapper{Recipient: r, required: required})
	}
	return rs, nil
}

// List returns the recipients to encrypt to.
func (rs *Recipients) List() []age.Recipient {
	var list []age.Recipient
	for _, r := range rs.wrapped {
		list = append(list, r)
	}
	return list
}

// Warn warns about the recipients that were used and are not post-quantum.
func (rs *Recipients) Warn() {
	var notPQ []notPostQuantum
	for _, r := range rs.wrapped {
		if r.notPQ != nil {
			notPQ = append(notPQ, *r.notPQ)
		}
	}
	pqcWarn(rs.warnings, notPQ)
}

type recipientWrapper struct {
	age.Recipient
	required string
	notPQ    *notPostQuantum
}

var _ age.RecipientWithLabels = (*recipientWrapper)(nil)

func (r *recipientWrapper) WrapWithLabels(fileKey []byte) ([]*age.Stanza, []string, error) {
	var stanzas []*age.Stanza
	var labels []string
	var err error
	if rl, ok := r.Recipient.(age.RecipientWithLabels); ok {
		stanzas, labels, err = rl.WrapWithLabels(fileKey)
	} else {
		stanzas, err = r.Wrap(fileKey)
	}
	if err != nil {
		return nil, nil, withPluginHints(err)
	}
	if slices.Contains(labels, "postquantum") {
		return stanzas, labels, nil
	}

	r.notPQ = &notPostQuantum{count: 1}
	switch rr := r.Recipient.(type) {
	case *age.X25519Recipient:
		r.notPQ.desc, r.notPQ.algorithm = rr.String(), "ECC"
	case *tag.Recipient:
		r.notPQ.desc, r.notPQ.algorithm = rr.String(), "ECC"
	case *agessh.Ed25519Recipient:
		r.notPQ.desc, r.notPQ.algorithm = sshKeyName(rr.String()), "ECC"
	case *agessh.RSARecipient:
		r.notPQ.desc, r.notPQ.algorithm = sshKeyName(rr.String()), "RSA"
	case *plugin.Recipient:
		name := rr.String()
		const head, tail = 40, 10
		if !strings.HasPrefix(name, "age1") {
			name = fmt.Sprintf("%q plugin identity", rr.Name())
		} else if len(name) > head+tail+len("[...]") {
			name = name[:head] + "[...]" + name[len(name)-tail:]
		}
		r.notPQ.desc = name
	default:
		r.notPQ.desc = fmt.Sprintf("%T", rr)
	}

	if r.required != "ALLOW_INSECURE" {
		return nil, nil, WithHints(errors.New("refusing to encrypt to recipients that are not post-quantum"),
			append(pqcHints([]notPostQuantum{*r.notPQ}), pqcGuidance,
				"force anyway with AGE_PQC_REQUIRED=ALLOW_INSECURE")...)
	}
	return stanzas, labels, nil
}

func sshKeyName(authorizedKey string) string {
	pk, _, _, _, err := ssh.ParseAuthorizedKey([]byte(authorizedKey))
	if err != nil {
		return "SSH key"
	}
	return pk.Type() + " " + ssh.FingerprintSHA256(pk)
}

// classicStanzas are the recipient stanza types known not to be post-quantum,
// with the public key algorithm they rely on and their names.
var classicStanzas = map[string]struct{ algorithm, singular, plural string }{
	"X25519":          {"ECC", "native X25519 recipient (age1...)", "native X25519 recipients (age1...)"},
	"ssh-ed25519":     {"ECC", "SSH Ed25519 key", "SSH Ed25519 keys"},
	"ssh-rsa":         {"RSA", "SSH RSA key", "SSH RSA keys"},
	"p256tagv2":       {"ECC", "P-256 tagged recipient (age1tag1...)", "P-256 tagged recipients (age1tag1...)"},
	"p256tag":         {"ECC", "P-256 tagged recipient (age1tag1...)", "P-256 tagged recipients (age1tag1...)"},
	"piv-p256":        {"ECC", "YubiKey or Secure Enclave recipient (age1yubikey1... or age1se1...)", "YubiKey or Secure Enclave recipients (age1yubikey1... or age1se1...)"},
	"tpm-ecc":         {"ECC", "TPM recipient (age1tpm1...)", "TPM recipients (age1tpm1...)"},
	"tlock":           {"ECC", "tlock recipient (age1tlock1...)", "tlock recipients (age1tlock1...)"},
	"ledger-k256":     {"ECC", "Ledger recipient (age1ledger1...)", "Ledger recipients (age1ledger1...)"},
	"gpg-v1":          {"ECC or RSA", "GPG recipient (age1gpg1...)", "GPG recipients (age1gpg1...)"},
	"resign-pkesk-v1": {"ECC or RSA", "OpenPGP card recipient (age1resign1...)", "OpenPGP card recipients (age1resign1...)"},
}

// notPostQuantumStanzas lists the entries of count, which maps stanza types to
// how many there are, that are known not to be post-quantum.
func notPostQuantumStanzas(count map[string]int) []notPostQuantum {
	var types []string
	for t, n := range count {
		if _, ok := classicStanzas[t]; ok && n > 0 {
			types = append(types, t)
		}
	}
	slices.Sort(types)
	var notPQ []notPostQuantum
	for _, t := range types {
		s, n := classicStanzas[t], count[t]
		desc := s.singular
		if n > 1 {
			desc = fmt.Sprintf("%d %s", n, s.plural)
		}
		notPQ = append(notPQ, notPostQuantum{desc: desc, count: n, algorithm: s.algorithm})
	}
	return notPQ
}

func pqcWarn(warnings string, notPQ []notPostQuantum) {
	if len(notPQ) == 0 || warnings == "SILENCE_I_KNOW_ITS_NOT_SAFE" {
		return
	}
	const warning = "the encrypted data could be decrypted by a future quantum computer"
	if warnings != "VERBOSE" {
		Warningf("%s, see https://age-encryption.org/pq-warning", warning)
		return
	}
	var other []string
	for _, algorithm := range []string{"ECC", "RSA"} {
		if slices.ContainsFunc(notPQ, func(r notPostQuantum) bool {
			return strings.Contains(r.algorithm, algorithm)
		}) {
			other = append(other, algorithm)
		}
	}
	suffix := ""
	if len(other) > 0 {
		suffix = " (or other " + strings.Join(other, " or ") + " cryptanalysis)"
	}
	WarningWithHint(warning+suffix, append(pqcHints(notPQ), pqcGuidance)...)
}

func pqcHints(notPQ []notPostQuantum) []string {
	var hints []string
	for _, algorithm := range []string{"ECC", "RSA", "ECC or RSA", ""} {
		var total int
		var list []string
		for _, r := range notPQ {
			if r.algorithm == algorithm {
				total += r.count
				list = append(list, "    "+r.desc)
			}
		}
		if total == 0 {
			continue
		}
		subject, relies := "the following recipient is", "relies"
		if total > 1 {
			subject, relies = "the following recipients are", "rely"
		}
		if algorithm == "" {
			hints = append(hints, subject+" not known to be post-quantum")
		} else {
			hints = append(hints, subject+" not post-quantum, and "+relies+" only on "+
				strings.Replace(algorithm, "ECC", "Elliptic Curve Cryptography", 1))
		}
		hints = append(hints, list...)
	}
	return hints
}

// withPluginHints adds hints to the errors about missing plugins.
func withPluginHints(err error) error {
	if e := new(plugin.NotFoundError); errors.As(err, &e) {
		return WithHints(err,
			fmt.Sprintf("you might want to install the %q plugin", e.Name),
			"visit https://age-encryption.org/awesome#plugins for a list of available plugins")
	}
	return err
}
