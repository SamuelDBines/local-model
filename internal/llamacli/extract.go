package llamacli

import (
	"os"
	"path/filepath"
	"sync"
)

var (
	extractOnce        sync.Once
	llamaCLIResolved   string
	llamaCLIExtractErr error
)

// CachedLlamaPath extracts Embedded once into the user cache dir (same behavior as the main agent binary).
func CachedLlamaPath() (string, error) {
	extractOnce.Do(func() {
		data, err := Embedded.ReadFile("bin/llama-cli")
		if err != nil {
			llamaCLIExtractErr = err
			return
		}

		dir, err := os.UserCacheDir()
		if err != nil {
			llamaCLIExtractErr = err
			return
		}

		targetDir := filepath.Join(dir, "ibm-prototype-engine", "bin")
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			llamaCLIExtractErr = err
			return
		}

		target := filepath.Join(targetDir, "llama-cli")

		if fi, err := os.Stat(target); err == nil && fi.Size() == int64(len(data)) {
			llamaCLIResolved = target
			return
		}

		if err := os.WriteFile(target, data, 0755); err != nil {
			llamaCLIExtractErr = err
			return
		}
		llamaCLIResolved = target
	})
	return llamaCLIResolved, llamaCLIExtractErr
}
