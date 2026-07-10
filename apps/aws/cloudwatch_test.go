package aws

import "testing"

func TestComputeUtilizationPercent(t *testing.T) {
	cases := []struct {
		name               string
		utilized, reserved float64
		want               float64
	}{
		{"half used", 512, 1024, 50},
		{"no reservation", 512, 0, 0},
		{"fully used", 1024, 1024, 100},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := computeUtilizationPercent(tc.utilized, tc.reserved); got != tc.want {
				t.Errorf("computeUtilizationPercent(%v, %v) = %v, want %v", tc.utilized, tc.reserved, got, tc.want)
			}
		})
	}
}
