package jobs_test

import (
	"os"
	"testing"

	"github.com/andrewcgraves/civic-scanner/api/internal/testbin"
)

func TestMain(m *testing.M) {
	os.Exit(testbin.Main(m))
}
