package main

import (
	"embed"
)

//go:embed bin/llama-cli
var llama embed.FS

//go:embed models
var mdeols embed.FS
