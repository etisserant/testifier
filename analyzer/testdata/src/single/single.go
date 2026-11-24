package single

import "testing"

func f(t *testing.T, err error) {
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatal(err)
	}
}
