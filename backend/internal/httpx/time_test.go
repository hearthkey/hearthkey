package httpx

import (
	"encoding/json"
	"testing"
	"time"
)

func TestTimeJSON(t *testing.T) {
	loc := time.FixedZone("plus2", 2*3600)
	in := time.Date(2026, 9, 9, 14, 30, 0, 123456789, loc)
	b, err := json.Marshal(struct {
		At   Time  `json:"at"`
		Opt  *Time `json:"opt"`
		Zero Time  `json:"zero"`
	}{At: NewTime(in), Opt: NewTimePtr(nil), Zero: NewTime(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"at":"2026-09-09T12:30:00.123Z","opt":null,"zero":"2026-01-01T00:00:00.000Z"}`
	if string(b) != want {
		t.Fatalf("got %s\nwant %s", b, want)
	}
	var out struct {
		At Time `json:"at"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if !out.At.Time().Equal(in.Truncate(time.Millisecond)) {
		t.Fatalf("round trip %s", out.At.Time())
	}
	if err := json.Unmarshal([]byte(`{"at":123}`), &out); err == nil {
		t.Fatal("number accepted as timestamp")
	}
}
