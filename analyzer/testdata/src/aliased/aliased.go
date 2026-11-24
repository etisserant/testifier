package aliased

import (
	"testing"

	must "github.com/stretchr/testify/require"
)

func f(t *testing.T, err error) {
	must.True(t, true)
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatal(err)
	}
}
