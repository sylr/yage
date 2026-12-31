yage
====

`yage` is a fork of `filippo.io/age/cmd/age` with added YAML support.

This project contains **no cryptographic logic**, all of that remains
[in the original project](https://github.com/FiloSottile/age).

`yage` encrypts YAML key values in place using YAML tag `!crypto/age` as marker.
It only support encoding strings.

Tag / attributes
----------------

```yaml
---
simpletag: !crypto/age simple value
doublequoted: !crypto/age:DoubleQuoted double quoted value
singlequoted: !crypto/age:SingleQuoted single quoted value
literal: !crypto/age:Literal literal value
flowed: !crypto/age:Flow flowed value
folded: !crypto/age:Folded folded value
notag: !crypto/age:Literal,NoTag literal untagged value # the NoTag attribute will cause yage to drop the tag when decrypting
```

Example
-------

```yaml
simpletag: !crypto/age simple value
```

```shell
$ yage --encrypt --yaml -R ~/.ssh/id_ed25519.pub < simple.yaml
simpletag: !crypto/age |-
  -----BEGIN AGE ENCRYPTED FILE-----
  YWdlLWVuY3J5cHRpb24ub3JnL3YxCi0+IHNzaC1lZDI1NTE5IEcwQmFrQSBHdk9o
  V3dDbTRSNlVuei82RDJlRnNaMnduTWpLSkZEbVlJdmdUdDdJNjJvCkVZdDZ6cTRu
  QWplUythdERuNldlTzJMR0p2VjI3UGx2OWt4Q3VaMDZXK0kKLS0tIG9ZZTZ4K2FM
  c2VKVXlLamJndE1JaDN5SkdwTjEyR0FIeXFHTEZDZGZWSGcKclDEC1Xo41AdhLa2
  rbzwJeC4KyynjhJbOvwRlCBJV6K479LbfLSicgKjk9g=
  -----END AGE ENCRYPTED FILE-----
```

⚠️ YAML formatting may be modified when encrypting/decrypting in place due to
limitations of the YAML library used. If you must conserve YAML formatting
you'll need to encrypt it as a regular file.

```
$ yage encrypt --yaml -R ~/.ssh/id_ed25519.pub -R ~/.ssh/someone@devnull.io.pub file.yaml > file.yaml.age
$ yage decrypt --yaml -i ~/.ssh/id_ed25519 file.yaml.age > file.yaml
$ yage rekey --yaml -i ~/.ssh/id_ed25519 -R ~/.ssh/id_ed25519.pub -R ~/.ssh/someone+else@devnull.io.pub file.yaml.age
```

Plugins
-------

[age plugins](https://age-encryption.org/awesome#plugins) are supported, both
with the recipients and identities they generate and, for the ones that don't
need any data, by name with `-j`:

```shell
$ yage encrypt --yaml -r age1yubikey1... file.yaml > file.yaml.age
$ yage decrypt --yaml -i yubikey-identity.txt file.yaml.age
$ yage decrypt --yaml -j batchpass file.yaml.age
```

Post-quantum encryption
-----------------------

Like `age`, `yage` warns when data is encrypted to recipients that are
[not post-quantum](https://age-encryption.org/pq-warning), such as X25519
(`age1...`) and SSH keys. `yage rekey` can move files to post-quantum keys,
which `age-keygen` generates by default since v1.4.0.

The same environment variables as `age` control this:

| Variable           | Value                         | Effect                                                  |
|--------------------|-------------------------------|---------------------------------------------------------|
| `AGE_PQC_WARNINGS` | `VERBOSE`                     | List the recipients that are not post-quantum           |
|                    | `SILENCE_I_KNOW_ITS_NOT_SAFE` | Disable the warnings                                    |
| `AGE_PQC_REQUIRED` | `ALLOW_INSECURE`              | Allow recipients that are not post-quantum (default)    |
|                    | `ALLOW_ONLY_DECRYPT`          | Refuse to encrypt to them                               |
|                    | `YES`                         | Also refuse to decrypt data encrypted to them           |

Install
-------

### Homebrew

```shell
$ brew install --cask sylr/tap/yage
```

### Nix

```shell
$ nix profile install github:sylr/nur-packages#yage
```

Or `pkgs.nur.repos.sylr.yage` with [NUR](https://github.com/nix-community/NUR).

### Docker

```shell
$ docker run --rm -i ghcr.io/sylr/yage:v2.2.0 yage --help
```

### From sources

```shell
$ mkdir ~/git && cd ~/git
$ git clone git@github.com:sylr/yage.git
$ cd yage && make install
```

### Binaries

You can find pre-built binaries in the [here](https://github.com/sylr/yage/releases).
