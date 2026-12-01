#!/bin/sh
# Generates shell completions into ./completions for the release archives,
# the Homebrew cask and the Nix package. Run by GoReleaser's before hooks.
set -eu

rm -rf completions
mkdir -p completions
go run . completion bash > completions/yage.bash
go run . completion zsh > completions/_yage
go run . completion fish > completions/yage.fish
