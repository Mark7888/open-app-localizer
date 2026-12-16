package buildinfo

import "testing"

func TestStampValue(t *testing.T) {
	for _, tc := range []struct {
		stamp string
		want  int64
	}{
		{"0", 0},
		{"12345", 12345},
		{"", 0},
		{"-5", 0},
		{"soon", 0},
	} {
		t.Run(tc.stamp, func(t *testing.T) {
			old := Stamp
			Stamp = tc.stamp
			t.Cleanup(func() { Stamp = old })
			if got := StampValue(); got != tc.want {
				t.Errorf("StampValue() = %d, want %d", got, tc.want)
			}
		})
	}
}
