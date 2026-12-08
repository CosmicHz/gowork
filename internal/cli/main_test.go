package cli

import (
	"io"
	"net/http"
	"os"
	"testing"

	"gowork/internal/holiday"
	"gowork/internal/testnet"
)

func TestMain(m *testing.M) {
	if os.Getenv("GOWORK_TEST_HOLIDAY_PROCESS") == "1" {
		http.DefaultTransport = stubTransport(func(*http.Request) (*http.Response, error) { return nil, io.EOF })
		if len(os.Args) == 2 && os.Args[1] == holiday.WarmupArg {
			runHolidayTestWorker()
		}
		Main(os.Args)
		os.Exit(0)
	}
	os.Exit(testnet.Block(m))
}
