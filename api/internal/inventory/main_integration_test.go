//go:build integration

package inventory_test

import (
	"os"
	"testing"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

func TestMain(m *testing.M) { os.Exit(testutil.Main(m)) }
