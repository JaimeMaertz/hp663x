//go:build windows

package hp663x

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
)

// Table 6-2's programmable maxima must reach the supply unchanged; v0.1.0
// clamped them to the rated values.
func TestSettingKeepsProgrammableRange(t *testing.T) {
	cases := []struct {
		v, hi float64
		want  string
	}{
		{20.4, maxVoltage["HP6632A"], "20.4"},
		{20.475, maxVoltage["HP6632A"], "20.475"},
		{20.6, maxVoltage["HP6632A"], "20.475"},
		{5.1, maxCurrent["HP6632A"], "5.1"},
		{51.188, maxVoltage["HP6633A"], "51.188"},
		{1.0238, maxCurrent["HP6634A"], "1.0238"},
		{0.00425, maxCurrent["HP6634A"], "0.00425"},
		{-3, maxVoltage["HP6632A"], "0"},
		{19.22, maxVoltage["HP6632A"], "19.22"},
		// Computed values (a ramp built with += 0.1) and residue.
		{0.1 + 0.2, maxVoltage["HP6632A"], "0.3"},
		{0.7999999999999999, maxVoltage["HP6632A"], "0.8"},
		{20.4749, maxVoltage["HP6632A"], "20.475"},
		{102.38, maxVoltage["HP6634A"], "102.38"},
		{0.00025, maxCurrent["HP6634A"], "0.00025"},
		// Five digits whose mantissa would exceed 65535: four digits.
		{7.1234, maxVoltage["HP6632A"], "7.123"},
		{70.123, maxVoltage["HP6634A"], "70.12"},
		{0.70123, maxCurrent["HP6634A"], "0.7012"},
		{6.5535, maxVoltage["HP6632A"], "6.5535"},
		// Outside Table 6-1's DATA range, or signed zero: sent as 0.
		{1e-70, maxVoltage["HP6632A"], "0"},
		{5e-324, maxVoltage["HP6632A"], "0"},
		{math.Copysign(0, -1), maxVoltage["HP6632A"], "0"},
	}
	for _, c := range cases {
		got, err := setting(c.v, c.hi)
		if err != nil || got != c.want {
			t.Errorf("setting(%g, %g) = %q, %v; want %q", c.v, c.hi, got, err, c.want)
		}
	}
	// A whole 0.1 V ramp, the way a caller steps a supply: never more than
	// 5 significant digits, never an exponent.
	for v := 0.0; v <= 20.4; v += 0.1 {
		s, _ := setting(v, maxVoltage["HP6632A"])
		digits := 0
		for _, r := range s {
			if r >= '0' && r <= '9' {
				digits++
			}
			if r == 'e' || r == 'E' {
				t.Fatalf("ramp value %v sent as %q (exponent)", v, s)
			}
		}
		if digits > 6 { // "0.0001" style leading zero counts as a digit here
			t.Fatalf("ramp value %v sent as %q (too many digits)", v, s)
		}
	}
}

// Over every model's whole range, in fine steps: never an exponent, never
// above the ceiling, never a mantissa beyond Table 6-1's 65535.
func TestSettingFitsDataRange(t *testing.T) {
	for _, m := range []string{"HP6632A", "HP6633A", "HP6634A"} {
		for _, hi := range []float64{maxVoltage[m], maxCurrent[m], maxOVP[m]} {
			for i := 0; i <= 100000; i++ {
				v := hi * float64(i) / 100000
				s, err := setting(v, hi)
				if err != nil {
					t.Fatal(err)
				}
				if strings.ContainsAny(s, "eE") || mantissa(s) > 65535 {
					t.Fatalf("%s: %v sent as %q", m, v, s)
				}
				if f, _ := strconv.ParseFloat(s, 64); f > hi {
					t.Fatalf("%s: %v sent as %q, above %g", m, v, s, hi)
				}
			}
		}
	}
}

func TestSettingRefusesNaNAndInf(t *testing.T) {
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := setting(v, 20.475); !errors.Is(err, ErrInvalidValue) {
			t.Errorf("setting(%v) error %v, want ErrInvalidValue", v, err)
		}
	}
}

func TestProgrammableRangesTable62(t *testing.T) {
	// Table 6-2, with Table 1-1 giving the model order.
	want := map[string][2]float64{"HP6632A": {20.475, 5.1188}, "HP6633A": {51.188, 2.0475}, "HP6634A": {102.38, 1.0238}}
	for m, w := range want {
		if maxVoltage[m] != w[0] || maxCurrent[m] != w[1] {
			t.Errorf("%s: %g V, %g A; want %g V, %g A", m, maxVoltage[m], maxCurrent[m], w[0], w[1])
		}
	}
}

func TestMaskAbove4095Refused(t *testing.T) {
	d := &Device{}
	if err := d.SetMaskRegister(4096); err == nil {
		t.Fatal("mask 4096 accepted")
	}
}
