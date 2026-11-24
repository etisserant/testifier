package stdonly

import (
	"os"
	"testing"
)

func f(t *testing.T) {
	// want +1 `error guard should use require\.NoError$`
	if err := os.Remove("name"); err != nil {
		t.Fatal(err)
	}
	// want +1 `error guard should use require\.NoError$`
	if err := os.Remove("other"); err != nil {
		t.Fatal(err)
	}
}
