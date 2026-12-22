package job

import (
	"testing"
	"time"
)

func TestJitter(t *testing.T) {
	for i := range 20 {
		d := retry(i)
		if d < 0 || d > min(5*time.Second<<i, 5*time.Minute) {
			t.Fatal(d)
		}
	}
}
