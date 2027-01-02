package instance

import (
	"errors"
	"testing"
)

func TestAcquireExcludesConcurrentOwnersAndReleases(t *testing.T) {
	directory := t.TempDir()
	first, err := Acquire(directory)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(directory); !errors.Is(err, ErrInUse) {
		t.Fatalf("second Acquire() error = %v, want ErrInUse", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	reopened, err := Acquire(directory)
	if err != nil {
		t.Fatalf("Acquire() after release failed: %v", err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
}
