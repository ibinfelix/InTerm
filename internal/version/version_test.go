package version

import "testing"

func TestString(t *testing.T) {
	old := Version
	t.Cleanup(func() { Version = old })
	for in, want := range map[string]string{"dev": "dev", "": "dev", "1.1.0": "v1.1.0", "v1.1.0-rc.1": "v1.1.0-rc.1", " 1.2.3 ": "v1.2.3"} {
		Version = in
		if got := String(); got != want {
			t.Errorf("Version=%q: got %q, want %q", in, got, want)
		}
	}
}
