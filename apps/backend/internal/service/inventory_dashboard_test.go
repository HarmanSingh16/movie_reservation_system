package service

import (
	"testing"
	"time"
)

func TestScreeningTime(t *testing.T) {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, input, utc string
	}{
		{"winter", "2027-01-04T18:30", "2027-01-04T23:30:00Z"},
		{"summer", "2027-07-04T18:30", "2027-07-04T22:30:00Z"},
		{"skipped time", "2027-03-14T02:30", ""},
		{"repeated time", "2027-11-07T01:30", ""},
		{"invalid calendar date", "2027-02-30T18:30", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := screeningTime(test.input, location)
			if test.utc == "" {
				if err != invalidScreeningTime {
					t.Fatalf("expected invalid screening time, got %v", err)
				}
				return
			}
			if err != nil || result.UTC().Format(time.RFC3339) != test.utc {
				t.Fatalf("screeningTime(%q) = %v, %v; want %s", test.input, result, err, test.utc)
			}
		})
	}
}
