// Copyright 2026 Sylvain Rabot
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file or at
// https://developers.google.com/open-source/licenses/bsd

package utils

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
)

func TestPostQuantumKeys(t *testing.T) {
	pub, err := os.ReadFile("../testdata/age-pq.pub")
	if err != nil {
		t.Fatal(err)
	}

	r, err := ParseRecipient(strings.TrimSpace(string(pub)))
	if err != nil {
		t.Fatalf("ParseRecipient: %v", err)
	}
	if _, ok := r.(*age.HybridRecipient); !ok {
		t.Fatalf("ParseRecipient returned %T, want *age.HybridRecipient", r)
	}

	recs, err := ParseRecipientsFile("../testdata/age-pq.pub", false)
	if err != nil {
		t.Fatalf("ParseRecipientsFile: %v", err)
	}

	ids, err := ParseIdentitiesFile("../testdata/age-pq.key", false)
	if err != nil {
		t.Fatalf("ParseIdentitiesFile: %v", err)
	}

	idRecs, err := IdentitiesToRecipients(ids)
	if err != nil {
		t.Fatalf("IdentitiesToRecipients: %v", err)
	}

	// Encrypt to the recipients from both sources, decrypt with the identity.
	for name, rs := range map[string][]age.Recipient{"recipients file": recs, "identity": idRecs} {
		var buf bytes.Buffer
		w, err := age.Encrypt(&buf, rs...)
		if err != nil {
			t.Fatalf("%s: Encrypt: %v", name, err)
		}
		if _, err := io.WriteString(w, "post-quantum"); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}

		rd, err := age.Decrypt(&buf, ids...)
		if err != nil {
			t.Fatalf("%s: Decrypt: %v", name, err)
		}
		out, err := io.ReadAll(rd)
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != "post-quantum" {
			t.Fatalf("%s: got %q", name, out)
		}
	}
}

// The tests below are from filippo.io/age/cmd/age.

func paddedFile(pad int, lines string) io.Reader {
	const chunkSize = 1 << 16
	chunk := strings.Repeat("#\n", chunkSize/2)
	var readers []io.Reader
	if pad%2 != 0 {
		readers = append(readers, strings.NewReader("\n"))
		pad--
	}
	for ; pad > chunkSize; pad -= chunkSize {
		readers = append(readers, strings.NewReader(chunk))
	}
	return io.MultiReader(append(readers,
		strings.NewReader(chunk[:pad]), strings.NewReader(lines))...)
}

func TestParseFileSizeLimit(t *testing.T) {
	const sizeLimit = 16 << 20
	const identity = "AGE-SECRET-KEY-1D6K0SGAX3NU66R4GYFZY0UQWCLM3UUSF3CXLW4KXZM342WQSJ82QKU59QJ\n"
	const recipient = "age1cy0su9fwf3gf9mw868g5yut09p6nytfmmnktexz2ya5uqg9vl9sss4euqm\n"
	tests := []struct {
		name  string
		entry string
		parse func(*testing.T, io.Reader) (int, error)
	}{
		{"identities", identity, func(_ *testing.T, r io.Reader) (int, error) {
			ids, err := parseIdentities(r)
			return len(ids), err
		}},
		{"recipients", recipient, func(t *testing.T, r io.Reader) (int, error) {
			name := filepath.Join(t.TempDir(), "recipients.txt")
			f, err := os.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.Copy(f, r); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			recipients, err := ParseRecipientsFile(name, false)
			return len(recipients), err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name+"/at limit", func(t *testing.T) {
			r := paddedFile(sizeLimit-4*len(tt.entry), strings.Repeat(tt.entry, 4))
			n, err := tt.parse(t, r)
			if err != nil {
				t.Fatal(err)
			}
			if n != 4 {
				t.Errorf("got %d entries, want 4", n)
			}
		})
		t.Run(tt.name+"/over limit", func(t *testing.T) {
			r := paddedFile(sizeLimit-4*len(tt.entry), strings.Repeat(tt.entry, 8))
			if _, err := tt.parse(t, r); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestUnsupportedSSHKey(t *testing.T) {
	tests := []struct {
		name, key, want string
		ok              bool
	}{
		{
			"truncated Ed25519",
			"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIH9pO5pz22JZEasoS2LEWWvJiUYI9M6l1uZc31FG",
			"", false,
		},
		{
			"type-only RSA",
			"ssh-rsa AAAAB3NzaC1yc2E=",
			"", false,
		},
		{
			"small RSA",
			"ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAAAgQCxlfoYpG04TTnmjocggQZI5l0fjvaUMky1ZD5zwktDKAgBj441OAtFj/3m7Gujpxx/8w3jjJoUXVtU+NFbcC972ROpPI4aPq3OR5SmuuR5bCr6efeZlyAEMY/DmbkeUe1TrvdU3VMDGJAvEEzT1wzokKt9PiwbV2jNkdPjaG5LDQ==",
			"ssh-rsa", true,
		},
		{
			"invalid Ed25519 point",
			"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIC",
			"", false,
		},
		{
			"unknown type",
			"totally-not-a-key AAAAEXRvdGFsbHktbm90LWEta2V5",
			"totally-not-a-key", true,
		},
		{
			"ECDSA",
			"ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBOSh0Qo5zaBE33EiJnxwIBuZml9Nt9rCfvGi++FniWSk8X/10EO4E7KMgqGLlkCTDNIcbuKcsgfMw1/tifB8aTc=",
			"ecdsa-sha2-nistp256", true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := unsupportedSSHKey(tt.key)
			if got != tt.want || ok != tt.ok {
				t.Errorf("unsupportedSSHKey() = %q, %v; want %q, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}
