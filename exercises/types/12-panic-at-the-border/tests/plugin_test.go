package plugin

import (
	"io"
	"testing"
)

// run reports a panic that escapes as a failed rule instead of stopping the test.
func run(t *testing.T, p func() error) (err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the panic %q escaped from Run", r)
		}
	}()
	return Run(p)
}

func TestRun(t *testing.T) {
	t.Run("a panic becomes an error", func(t *testing.T) {
		err := run(t, func() error { panic("boom") })
		if err == nil || err.Error() != "plugin panicked: boom" {
			t.Errorf("Run returned %v, want \"plugin panicked: boom\"", err)
		}
	})
	t.Run("a plugin that works gives no error", func(t *testing.T) {
		if err := run(t, func() error { return nil }); err != nil {
			t.Errorf("Run returned %v, want no error", err)
		}
	})
	t.Run("a plugin's own error is passed on", func(t *testing.T) {
		if err := run(t, func() error { return io.EOF }); err != io.EOF {
			t.Errorf("Run returned %v, want EOF", err)
		}
	})
}
