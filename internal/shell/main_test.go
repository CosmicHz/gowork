package shell

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"gowork/internal/testnet"
)

func TestMain(m *testing.M) {
	// Run the actual Go Windows argv decoder, not cmd.exe's argument rules.
	if path := os.Getenv("GOWORK_TEST_CAPTURE_ARGS"); path != "" {
		args := make([]string, len(os.Args)-1)
		copy(args, os.Args[1:])
		raw, err := json.Marshal(args)
		if err != nil || os.WriteFile(path, raw, 0o600) != nil {
			os.Exit(1)
		}
		if target := os.Getenv("GOWORK_TEST_TARGET"); target != "" {
			cwdFile, ok := strings.CutPrefix(args[0], "--cwd-file=")
			if !ok || os.WriteFile(cwdFile, []byte(target), 0o600) != nil {
				os.Exit(1)
			}
		}
		os.Exit(0)
	}
	os.Exit(testnet.Block(m))
}
