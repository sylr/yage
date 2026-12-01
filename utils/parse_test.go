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
