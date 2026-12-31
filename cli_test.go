// Copyright 2026 Sylvain Rabot
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file or at
// https://developers.google.com/open-source/licenses/bsd

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"filippo.io/age"
	"filippo.io/age/plugin"
)

const (
	classicRecipient = "age1xmwwc06ly3ee5rytxm9mflaz2u56jjj36s0mypdrwsvlul66mv4q47ryef"
	classicIdentity  = "AGE-SECRET-KEY-1EGTZVFFV20835NWYV6270LXYVK2VKNX2MMDKWYKLMGR48UAWX40Q2P2LM0\n"
	pluginRecipient  = "age1test10qdmzv9q"
	pluginIdentity   = "AGE-PLUGIN-TEST-10Q32NLXM\n"
	silence          = "AGE_PQC_WARNINGS=SILENCE_I_KNOW_ITS_NOT_SAFE"
	warning          = "yage: warning: the encrypted data could be decrypted by a future quantum computer"
)

// TestMain runs the test binary as yage, or as a plugin, when a test executes
// it as such.
func TestMain(m *testing.M) {
	if strings.HasPrefix(filepath.Base(os.Args[0]), "age-plugin-test") {
		p, err := plugin.New("test")
		if err != nil {
			panic(err)
		}
		p.HandleRecipient(func([]byte) (age.Recipient, error) { return testPlugin{}, nil })
		p.HandleIdentity(func([]byte) (age.Identity, error) { return testPlugin{}, nil })
		p.HandleIdentityAsRecipient(func([]byte) (age.Recipient, error) { return testPlugin{}, nil })
		os.Exit(p.Main())
	}
	if os.Getenv("YAGE_TEST_MAIN") != "" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type testPlugin struct{}

func (testPlugin) Wrap(fileKey []byte) ([]*age.Stanza, error) {
	return []*age.Stanza{{Type: "test", Body: fileKey}}, nil
}

func (testPlugin) Unwrap(ss []*age.Stanza) ([]byte, error) {
	if len(ss) == 1 && ss[0].Type == "test" {
		return ss[0].Body, nil
	}
	return nil, age.ErrIncorrectIdentity
}

type cli struct {
	t   *testing.T
	dir string
	env []string
}

func newCLI(t *testing.T, env ...string) *cli {
	t.Parallel()
	c := &cli{t: t, dir: t.TempDir(), env: env}
	c.write("classic.key", classicIdentity)
	c.write("plugin.key", pluginIdentity)
	for _, name := range []string{"age-pq.key", "age-pq.pub"} {
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		c.write(name, string(b))
	}
	return c
}

func (c *cli) write(name, content string) {
	c.t.Helper()
	if err := os.WriteFile(filepath.Join(c.dir, name), []byte(content), 0o600); err != nil {
		c.t.Fatal(err)
	}
}

func (c *cli) run(stdin string, args ...string) (stdout, stderr string, err error) {
	c.t.Helper()
	exe, err := os.Executable()
	if err != nil {
		c.t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	cmd := exec.Command(exe, args...)
	cmd.Dir = c.dir
	// Don't let the tests use the SSH keys of the user.
	cmd.Env = append(os.Environ(), "YAGE_TEST_MAIN=1", "HOME="+c.dir, "PATH="+c.dir,
		"AGE_PQC_REQUIRED=", "AGE_PQC_WARNINGS=")
	cmd.Env = append(cmd.Env, c.env...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

func (c *cli) ok(stdin string, args ...string) (stdout, stderr string) {
	c.t.Helper()
	stdout, stderr, err := c.run(stdin, args...)
	if err != nil {
		c.t.Fatalf("yage %q: %v\n%s", args, err, stderr)
	}
	return stdout, stderr
}

func (c *cli) fail(want, stdin string, args ...string) (stderr string) {
	c.t.Helper()
	_, stderr, err := c.run(stdin, args...)
	if err == nil {
		c.t.Fatalf("yage %q: unexpected success", args)
	}
	c.contains(stderr, want)
	return stderr
}

func (c *cli) contains(s, want string) {
	c.t.Helper()
	if !strings.Contains(s, want) {
		c.t.Errorf("got %q, want it to contain %q", s, want)
	}
}

func (c *cli) equal(got, want string) {
	c.t.Helper()
	if got != want {
		c.t.Errorf("got %q, want %q", got, want)
	}
}

func TestCLIPlugin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs symlinks")
	}
	c := newCLI(t, silence)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, filepath.Join(c.dir, "age-plugin-test")); err != nil {
		t.Fatal(err)
	}

	enc, _ := c.ok("secret", "encrypt", "-r", pluginRecipient)
	for _, id := range [][]string{{"-i", "plugin.key"}, {"-j", "test"}} {
		out, _ := c.ok(enc, append([]string{"decrypt"}, id...)...)
		c.equal(out, "secret")
	}
	for _, id := range [][]string{{"-i", "plugin.key"}, {"-j", "test"}} {
		enc, _ := c.ok("secret", append([]string{"encrypt"}, id...)...)
		out, _ := c.ok(enc, "decrypt", "-j", "test")
		c.equal(out, "secret")
	}

	enc, _ = c.ok("a: !crypto/age secret\n", "encrypt", "-y", "-r", pluginRecipient)
	enc, _ = c.ok(enc, "rekey", "-y", "-j", "test", "-r", classicRecipient)
	out, _ := c.ok(enc, "decrypt", "-y", "-i", "classic.key")
	c.equal(out, "a: !crypto/age secret\n")
}

func TestCLIPluginNotFound(t *testing.T) {
	c := newCLI(t, silence)
	for _, flag := range []string{"--armor", "--yaml"} {
		stderr := c.fail(`"test" plugin not found`, "a: !crypto/age secret\n", "encrypt", flag, "-r", pluginRecipient)
		c.contains(stderr, "awesome#plugins")
	}
}

func TestCLITagRecipient(t *testing.T) {
	c := newCLI(t, silence)
	// The compressed P-256 generator.
	r := plugin.EncodeRecipient("tag", []byte{
		0x03, 0x6b, 0x17, 0xd1, 0xf2, 0xe1, 0x2c, 0x42, 0x47, 0xf8, 0xbc, 0xe6, 0xe5, 0x63, 0xa4, 0x40, 0xf2,
		0x77, 0x03, 0x7d, 0x81, 0x2d, 0xeb, 0x33, 0xa0, 0xf4, 0xa1, 0x39, 0x45, 0xd8, 0x98, 0xc2, 0x96,
	})
	enc, _ := c.ok("secret", "encrypt", "-r", r)
	c.contains(enc, "\n-> p256tag")
}

func TestCLIPostQuantum(t *testing.T) {
	const yamlInput = "a: !crypto/age one\nb: !crypto/age two\n"
	for _, mode := range []string{"--armor", "--yaml"} {
		t.Run(mode, func(t *testing.T) {
			c := newCLI(t)
			dec := []string{"decrypt"}
			if mode == "--yaml" {
				dec = append(dec, "--yaml")
			}
			classicDec := append(dec[:len(dec):len(dec)], "-i", "classic.key")

			// One warning, regardless of the number of values.
			classic, stderr := c.ok(yamlInput, "encrypt", mode, "-r", classicRecipient)
			c.equal(stderr, warning+", see https://age-encryption.org/pq-warning\n")
			out, stderr := c.ok(classic, classicDec...)
			c.equal(out, yamlInput)
			c.equal(stderr, warning+", see https://age-encryption.org/pq-warning\n")

			// No warnings when it is post-quantum, or when decryption fails.
			pq, stderr := c.ok(yamlInput, "encrypt", mode, "-R", "age-pq.pub")
			c.equal(stderr, "")
			_, stderr = c.ok(pq, append(dec[:len(dec):len(dec)], "-i", "age-pq.key")...)
			c.equal(stderr, "")
			if stderr := c.fail("no identity matched", classic, append(dec[:len(dec):len(dec)], "-i", "age-pq.key")...); strings.Contains(stderr, "warning") {
				t.Errorf("unexpected warning: %q", stderr)
			}

			// rekey only warns about its output.
			_, stderr = c.ok(classic, "rekey", mode, "-i", "classic.key", "-R", "age-pq.pub")
			c.equal(stderr, "")
			_, stderr = c.ok(pq, "rekey", mode, "-i", "age-pq.key", "-r", classicRecipient)
			c.contains(stderr, warning)

			c.env = []string{"AGE_PQC_WARNINGS=VERBOSE"}
			_, stderr = c.ok(yamlInput, "encrypt", mode, "-r", classicRecipient)
			c.contains(stderr, "yage: hint:     "+classicRecipient+"\n")
			_, stderr = c.ok(classic, classicDec...)
			c.contains(stderr, "yage: hint:     native X25519 recipient (age1...)\n")

			c.env = []string{silence}
			_, stderr = c.ok(classic, classicDec...)
			c.equal(stderr, "")

			c.env = []string{"AGE_PQC_REQUIRED=ALLOW_ONLY_DECRYPT", silence}
			c.fail("refusing to encrypt", yamlInput, "encrypt", mode, "-r", classicRecipient)
			c.ok(classic, classicDec...)

			c.env = []string{"AGE_PQC_REQUIRED=YES"}
			c.fail("refusing to decrypt", classic, classicDec...)
			c.ok(yamlInput, "encrypt", mode, "-R", "age-pq.pub")

			c.env = []string{"AGE_PQC_REQUIRED=NO"}
			c.fail("invalid AGE_PQC_REQUIRED", yamlInput, "encrypt", mode, "-R", "age-pq.pub")
			c.env = []string{"AGE_PQC_WARNINGS=1"}
			c.fail("invalid AGE_PQC_WARNINGS", classic, classicDec...)
		})
	}
}

func TestCLIOutput(t *testing.T) {
	c := newCLI(t, silence)
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(c.dir, name))
		return err == nil
	}

	// An empty plaintext creates the output, or reports that it can't.
	c.ok("", "encrypt", "-r", classicRecipient, "-o", "empty.age")
	c.ok("", "decrypt", "-i", "classic.key", "-o", "empty", "empty.age")
	if !exists("empty") {
		t.Error("the empty output was not created")
	}
	c.fail("missing", "", "decrypt", "-i", "classic.key", "-o", "missing/empty", "empty.age")

	// Existing files are not overwritten, wherever the input comes from.
	c.fail("exists", "", "decrypt", "-i", "classic.key", "-o", "classic.key", "empty.age")
	c.fail("exists", "input", "encrypt", "-r", classicRecipient, "-o", "classic.key")

	// Failures don't create the output.
	enc, _ := c.ok("secret", "encrypt", "-r", classicRecipient)
	c.fail("failed to decrypt", enc[:len(enc)-1]+"\x00", "decrypt", "-i", "classic.key", "-o", "corrupt")
	c.fail("no identity matched", enc, "decrypt", "-i", "age-pq.key", "-o", "corrupt")
	if exists("corrupt") {
		t.Error("the output was created")
	}
}

func TestCLIInput(t *testing.T) {
	c := newCLI(t, silence)

	enc, _ := c.ok("secret", "encrypt", "-a", "-r", classicRecipient)
	out, _ := c.ok("\n \n"+enc, "decrypt", "-i", "classic.key")
	c.equal(out, "secret")

	c.contains(c.fail("no identity matched", enc, "decrypt"), "hint: specify identities")
	c.fail("PowerShell", "age-encryption.org/v1\r\n-> X25519", "decrypt", "-i", "classic.key")

	// Standard input can only be used once.
	c.write("input", "secret")
	c.ok(classicRecipient, "encrypt", "-R", "-", "input")
	c.fail("multiple purposes", classicRecipient, "encrypt", "-R", "-")
	c.fail("multiple purposes", classicRecipient, "encrypt", "-R", "-", "-i", "-", "input")

	c.fail("can't be combined", "secret", "encrypt", "-p", "-i", "classic.key")
	c.fail("can't be combined", "secret", "encrypt", "-p", "-j", "test")
	c.fail("recipients were removed", "secret", "encrypt", "-r", "github:someone")

	_, stderr := c.ok("secret", "encrypt", "-r", classicRecipient, "-r", classicRecipient)
	c.contains(stderr, "duplicate recipient")

	// Mixed up files are reported without printing the keys.
	stderr = c.fail("apparent identity found", "secret", "encrypt", "-R", "classic.key")
	if strings.Contains(stderr, "AGE-SECRET-KEY") {
		t.Errorf("the identity was printed: %q", stderr)
	}
	c.write("classic.pub", classicRecipient)
	c.fail("apparent recipient found", enc, "decrypt", "-i", "classic.pub")
}
