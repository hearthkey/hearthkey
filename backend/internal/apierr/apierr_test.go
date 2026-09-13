package apierr

import (
	"errors"
	"fmt"
	"testing"
)

var (
	errFirst  = New("test_first", "the first failure")
	errSecond = New("test_second", "the second failure")
)

func TestErrorText(t *testing.T) {
	if errFirst.Error() != "the first failure" || errFirst.Code != "test_first" || errFirst.Params != nil {
		t.Fatalf("sentinel %+v", errFirst)
	}
}

func TestWithKeepsTheSentinelComparable(t *testing.T) {
	withParams := errFirst.With(map[string]any{"max": 256})
	if withParams == errFirst {
		t.Fatal("With returned the sentinel itself")
	}
	if errFirst.Params != nil {
		t.Fatalf("With mutated the sentinel: %+v", errFirst.Params)
	}
	if withParams.Params["max"] != 256 || withParams.Error() != errFirst.Error() || withParams.Code != errFirst.Code {
		t.Fatalf("copy %+v", withParams)
	}
	if !errors.Is(withParams, errFirst) || !errors.Is(errFirst, withParams) {
		t.Fatal("a copy does not match its sentinel")
	}
	if errors.Is(withParams, errSecond) {
		t.Fatal("a copy matches an unrelated code")
	}
	// A copy stays coded through a wrap, which is how a handler reports one.
	wrapped := fmt.Errorf("put secret: %w", withParams)
	var coded *Error
	if !errors.As(wrapped, &coded) || coded.Params["max"] != 256 {
		t.Fatalf("As through a wrap: %+v", coded)
	}
	// The params map is copied, so a caller's map cannot change the error.
	params := map[string]any{"reason": "database"}
	e := errSecond.With(params)
	params["reason"] = "keys"
	if e.Params["reason"] != "database" {
		t.Fatalf("params not copied: %+v", e.Params)
	}
}

func TestNewPanicsOnDuplicate(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic on a duplicate code")
		}
	}()
	_ = New("test_first", "again")
}

func TestCodesAreSortedAndComplete(t *testing.T) {
	codes := Codes()
	seen := map[string]bool{}
	for i, code := range codes {
		if i > 0 && codes[i-1] >= code {
			t.Fatalf("codes are not sorted: %v", codes)
		}
		seen[code] = true
	}
	if !seen["test_first"] || !seen["test_second"] {
		t.Fatalf("registered codes missing from %v", codes)
	}
}
