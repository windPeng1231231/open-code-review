package stdout

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"testing"
)

func TestWriterDefaultsToOsStdout(t *testing.T) {
	if Writer() != os.Stdout {
		t.Errorf("Writer() = %v, want os.Stdout", Writer())
	}
}

func TestQuietDiscardsAndRestores(t *testing.T) {
	original := Writer()

	restore := Quiet()
	if Writer() != io.Discard {
		t.Errorf("Writer() during Quiet = %v, want io.Discard", Writer())
	}
	fmt.Fprint(Writer(), "swallowed")

	restore()
	if Writer() != original {
		t.Errorf("Writer() after restore = %v, want %v", Writer(), original)
	}
}

func TestQuietRestoresPreviousCustomWriter(t *testing.T) {
	original := Writer()
	t.Cleanup(func() {
		mu.Lock()
		w = original
		mu.Unlock()
	})

	var buf bytes.Buffer
	mu.Lock()
	w = &buf
	mu.Unlock()

	restore := Quiet()
	fmt.Fprint(Writer(), "hidden")
	restore()

	fmt.Fprint(Writer(), "visible")
	if got := buf.String(); got != "visible" {
		t.Errorf("buffer = %q, want %q", got, "visible")
	}
}
