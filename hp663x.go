//go:build windows

// Package hp663x drives an HP 6632A, 6633A, or 6634A system DC power
// supply over GPIB, using github.com/JaimeMaertz/gpib to talk to the
// instrument. Command mnemonics, register layouts, and error/self-test
// codes follow the HP 6632A/33A/34A Operating Manual (HP part no.
// 5957-6360), Section VI — Remote Programming.
//
// A Device is not safe for concurrent use — see gpib.Device.
package hp663x

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/JaimeMaertz/gpib"
)

// ErrUnknownModel is returned by methods that need the connected supply's
// model to look up its voltage/current/OVP ceiling (Table 6-2). It's
// returned when a Device wasn't opened via New, or was opened against an
// ID that isn't a recognized 6632A/33A/34A.
var ErrUnknownModel = errors.New("hp663x: unknown model")

// Per-model programmable ranges, Table 6-2 of the Operating Manual. These
// are 2.375% above the rated 20/50/100 V and 5/2/1 A (Table 6-2's
// footnote); the model order is from Table 1-1's programming-range rows.
// The set of keys also defines which ID? responses New recognizes.
var (
	maxVoltage = map[string]float64{"HP6632A": 20.475, "HP6633A": 51.188, "HP6634A": 102.38}
	maxCurrent = map[string]float64{"HP6632A": 5.1188, "HP6633A": 2.0475, "HP6634A": 1.0238}
	maxOVP     = map[string]float64{"HP6632A": 22, "HP6633A": 55, "HP6634A": 110}
)

// ErrInvalidValue is returned for a NaN or infinite setting, which would
// otherwise go to the supply as text it rejects.
var ErrInvalidValue = errors.New("hp663x: value is NaN or infinite")

// setting formats v for VSET/ISET/OVSET after clamping it to [0, hi], with
// at most 5 significant digits. That is the width of Table 6-2's own
// values (20.475, 5.1188, 102.38: each mantissa fits the 16-bit "65535" of
// Table 6-1's DATA range) and finer than every model's resolution. A
// computed value such as 0.1+0.2 goes out as "0.3", not
// "0.30000000000000004", and nothing goes out in exponent form: anything
// below 1e-4 (under every resolution in Table 6-2) is sent as 0, which also
// turns -0 into 0.
func setting(v, hi float64) (string, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "", ErrInvalidValue
	}
	v = clamp(v, 0, hi)
	if v < 1e-4 {
		v = 0
	}
	s := strconv.FormatFloat(v, 'g', 5, 64)
	if mantissa(s) > 65535 {
		// Five digits can still exceed the 16-bit DATA mantissa whenever
		// the leading digits are 6.5536 or more (7.1234, 70.123); four
		// never do, and stay finer than every resolution in Table 6-2.
		s = strconv.FormatFloat(v, 'g', 4, 64)
	}
	return s, nil
}

// mantissa returns the digits of a plain decimal string as an integer,
// ignoring the decimal point and leading zeros ("0.70123" → 70123).
func mantissa(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n = n*10 + int(r-'0')
		}
	}
	return n
}

// Device controls one HP 6632A/33A/34A power supply over GPIB. The zero
// value is not usable; call New to obtain a ready Device.
type Device struct {
	model string
	name  string
	gpib  gpib.Device
}

// New opens the named GPIB device at address, queries its ID (ID?), and
// returns a Device ready for use. It returns an error wrapping
// ErrUnknownModel if the instrument doesn't identify as an HP6632A,
// HP6633A, or HP6634A.
func New(name string, address uint16) (*Device, error) {
	d := &Device{name: name}

	if err := d.gpib.Open(name, address); err != nil {
		return nil, fmt.Errorf("hp663x: opening %q: %w", name, err)
	}

	id, err := d.GetID()
	if err != nil {
		d.gpib.Close()
		return nil, fmt.Errorf("hp663x: querying ID: %w", err)
	}

	if _, ok := maxVoltage[id]; !ok {
		d.gpib.Close()
		return nil, fmt.Errorf("hp663x: unrecognized device ID %q: %w", id, ErrUnknownModel)
	}
	d.model = id

	return d, nil
}

// GetModel returns the model ID New recognized ("HP6632A", "HP6633A", or
// "HP6634A"), or "" for a zero-value Device.
func (d *Device) GetModel() string {
	return d.model
}

// GetID sends ID? and returns the supply's model number (paragraph 6-34).
func (d *Device) GetID() (string, error) {
	return d.WriteRead("ID?")
}

// GetI sends IOUT? and returns the measured output current, in amps
// (paragraph 6-11).
func (d *Device) GetI() (string, error) {
	return d.WriteRead("IOUT?")
}

// GetV sends VOUT? and returns the measured output voltage, in volts
// (paragraph 6-11).
func (d *Device) GetV() (string, error) {
	return d.WriteRead("VOUT?")
}

// GetFault sends FAULT? and returns the Fault register as a decimal
// string. Decode it with DecodeStatus; reading clears the register
// (paragraph 6-21).
func (d *Device) GetFault() (string, error) {
	return d.WriteRead("FAULT?")
}

// GetStatus sends STS? and returns the present Status register as a
// decimal string. Decode it with DecodeStatus (paragraph 6-19).
func (d *Device) GetStatus() (string, error) {
	return d.WriteRead("STS?")
}

// GetAccumulatedStatus sends ASTS? and returns the Accumulated Status
// register as a decimal string — bits set here were true at some point
// since the register was last read, even if only momentarily. Decode it
// with DecodeStatus; reading resets it to the present Status register
// (paragraph 6-20).
func (d *Device) GetAccumulatedStatus() (string, error) {
	return d.WriteRead("ASTS?")
}

// GetError sends ERR? and returns the pending programming/calibration
// error code (0-59; 0 is "no error"). See Table 6-6 in the manual for what
// each code means. Reading clears the error bit (paragraph 6-29).
func (d *Device) GetError() (string, error) {
	return d.WriteRead("ERR?")
}

// GetTest sends TEST? to run the supply's self-test and returns the
// failure code (0 is "passed"; see Table 6-7 in the manual). Unlike the
// power-on self-test, this doesn't disturb the programmed output state
// (paragraph 6-33).
func (d *Device) GetTest() (string, error) {
	return d.WriteRead("TEST?")
}

// GetRomID sends ROM? and returns the firmware version: three characters
// for the HP-IB interface ROM, a space, then three for the power-supply
// interface ROM (paragraph 6-35).
func (d *Device) GetRomID() (string, error) {
	return d.WriteRead("ROM?")
}

// SetVoltage sends VSET, clamped to [0, the model's programmable maximum]
// from Table 6-2 (20.475, 51.188 or 102.38 V). A negative value is sent as
// 0, the safe direction (the supply itself would reject it). It returns
// ErrUnknownModel if the Device's model isn't recognized, and
// ErrInvalidValue for NaN or ±Inf.
func (d *Device) SetVoltage(voltage float64) error {
	ceiling, ok := maxVoltage[d.model]
	if !ok {
		return ErrUnknownModel
	}
	v, err := setting(voltage, ceiling)
	if err != nil {
		return err
	}
	return d.gpib.Write("VSET " + v)
}

// SetCurrent sends ISET, clamped to [0, the model's programmable maximum]
// from Table 6-2 (5.1188, 2.0475 or 1.0238 A). Values below the model's
// minimum are raised to it by the supply without an error (Table 6-2,
// second footnote). Errors as for SetVoltage.
func (d *Device) SetCurrent(current float64) error {
	ceiling, ok := maxCurrent[d.model]
	if !ok {
		return ErrUnknownModel
	}
	v, err := setting(current, ceiling)
	if err != nil {
		return err
	}
	return d.gpib.Write("ISET " + v)
}

// SetOVP sends OVSET, clamped to [0, model max] from Table 6-2 (22, 55 or
// 110 V). Tripping OVP fires the SCR crowbar and disables the output until
// ResetOVPandOCP or ResetSettingsToPowerOn is sent (paragraph 6-12).
// Errors as for SetVoltage.
func (d *Device) SetOVP(voltage float64) error {
	ceiling, ok := maxOVP[d.model]
	if !ok {
		return ErrUnknownModel
	}
	v, err := setting(voltage, ceiling)
	if err != nil {
		return err
	}
	return d.gpib.Write("OVSET " + v)
}

// SetOCP sends OCP 1 or OCP 0 to arm or disarm overcurrent protection
// (paragraph 6-12). Arming alone doesn't trip it — the output must also
// enter CC mode while armed.
func (d *Device) SetOCP(enable bool) error {
	return d.gpib.Write("OCP " + bit(enable))
}

// ResetOVPandOCP sends RST to clear a tripped OVP or OCP condition and
// re-enable the output. The condition that caused the trip must be
// removed first, or the output will disable again (paragraph 6-13).
func (d *Device) ResetOVPandOCP() error {
	return d.gpib.Write("RST")
}

// SetOutput sends OUT 1 or OUT 0 to enable or disable the output
// (paragraph 6-14). While disabled, the supply still accepts commands
// that take effect once the output is re-enabled.
func (d *Device) SetOutput(enable bool) error {
	return d.gpib.Write("OUT " + bit(enable))
}

// ResetSettingsToPowerOn sends CLR to return the supply to its power-on
// default state and clear the PON bit in the Serial Poll register. It
// takes longer than an average command while internal circuits settle
// (paragraph 6-15). A GPIB device clear has the same effect on this supply
// (same paragraph), which is why this driver never sends one, not even
// after a read timeout; don't call gpib's Clear on it either.
func (d *Device) ResetSettingsToPowerOn() error {
	return d.gpib.Write("CLR")
}

// SetMaskRegister sends UNMASK to select which Status register bits
// (Table 6-4) set the corresponding bit in the Fault register when they
// go true. mask must be 0-4095 (paragraph 6-21); a larger value is an
// error, not clamped, since 4095 would unmask every condition.
func (d *Device) SetMaskRegister(mask uint16) error {
	if mask > 4095 {
		return fmt.Errorf("hp663x: mask %d out of range 0-4095", mask)
	}
	return d.gpib.Write(fmt.Sprintf("UNMASK %d", mask))
}

// EnableServiceRequest sends SRQ 1 or SRQ 0 to arm or disarm SRQ
// interrupts on a fault (paragraph 6-25).
func (d *Device) EnableServiceRequest(enable bool) error {
	return d.gpib.Write("SRQ " + bit(enable))
}

// EnablePowerOnServiceRequest sends PON 1 or PON 0 to arm or disarm an
// SRQ on power-up (paragraph 6-26). The supply only accepts one PON
// command per AC power cycle; sending a second raises ERR 2.
func (d *Device) EnablePowerOnServiceRequest(enable bool) error {
	return d.gpib.Write("PON " + bit(enable))
}

// Write sends an arbitrary command string to the supply.
func (d *Device) Write(command string) error {
	return d.gpib.Write(command)
}

// WriteRead sends command and returns the supply's response.
func (d *Device) WriteRead(command string) (string, error) {
	if err := d.gpib.Write(command); err != nil {
		return "", err
	}
	return d.gpib.Read()
}

// Close takes the underlying GPIB device offline. Safe to call even if
// New never succeeded.
func (d *Device) Close() error {
	return d.gpib.Close()
}

// bit renders enable as the "1"/"0" DATA argument the supply's boolean
// commands expect.
func bit(enable bool) string {
	if enable {
		return "1"
	}
	return "0"
}

// clamp restricts v to [lo, hi].
func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// statusFlags names the bits shared by the Status, Accumulated Status,
// Fault, and Mask registers (Table 6-4). Bit 5 (weight 32) is reserved
// and not assigned, so it's omitted here.
var statusFlags = []struct {
	mask uint16
	name string
}{
	{2048, "NORM"},
	{1024, "FAST"},
	{512, "-CC"},
	{256, "INH"},
	{128, "ERR"},
	{64, "OC"},
	{16, "OT"},
	{8, "OV"},
	{4, "UNR"},
	{2, "+CC"},
	{1, "CV"},
}

// DecodeStatus renders a Status, Accumulated Status, Fault, or Mask
// register value (they share one bit layout, Table 6-4) as its set
// condition names, e.g. "CV, NORM". It returns "No status bits set" if
// status is 0.
func DecodeStatus(status uint16) string {
	var active []string

	for _, flag := range statusFlags {
		if status&flag.mask != 0 {
			active = append(active, flag.name)
		}
	}

	if len(active) == 0 {
		return "No status bits set"
	}

	return strings.Join(active, ", ")
}
