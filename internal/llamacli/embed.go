package llamacli

import "embed"

// Embedded llama-cli binary — populate internal/llamacli/bin/llama-cli before build (see makefile).
//
//go:embed bin/llama-cli
var Embedded embed.FS
