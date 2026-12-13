# hp663x

A Go driver for the **HP 6632A, 6633A, and 6634A system DC power supplies**, built on top of [`github.com/JaimeMaertz/gpib`](https://github.com/JaimeMaertz/gpib) — so it inherits that package's properties: no cgo, Windows only.

Command mnemonics, register layouts, and error/self-test codes follow the *HP 6632A/33A/34A Operating Manual* (HP part no. 5957-6360), Section VI — Remote Programming.

## Requirements

- Windows
- [NI-488.2 driver](https://www.ni.com/en/support/downloads/drivers/download.ni-488-2.html) installed
- An HP 6632A, 6633A, or 6634A on the GPIB bus

## Install

```
go get github.com/JaimeMaertz/hp663x
```

## Usage

```go
ps, err := hp663x.New("supply", 5)
if err != nil {
    log.Fatal(err)
}
defer ps.Close()

if err := ps.SetVoltage(5); err != nil {
    log.Fatal(err)
}
if err := ps.SetCurrent(0.5); err != nil {
    log.Fatal(err)
}
if err := ps.SetOutput(true); err != nil {
    log.Fatal(err)
}

vout, err := ps.GetV()
if err != nil {
    log.Fatal(err)
}
fmt.Println(vout)
```

See [`examples/basic`](examples/basic) for a complete program, including decoding the status register with `DecodeStatus`.

## API

`New` opens the supply and identifies it via `ID?`; it fails with an error wrapping `ErrUnknownModel` if the response isn't a recognized 6632A/33A/34A. Every setter (`SetVoltage`, `SetCurrent`, `SetOVP`, `SetOCP`, `SetOutput`, `SetMaskRegister`, `EnableServiceRequest`, `EnablePowerOnServiceRequest`, `ResetOVPandOCP`, `ResetSettingsToPowerOn`) sends its command over GPIB and returns any GPIB-level `error`; nothing is printed. **Errors the supply finds in a command itself (Table 6-6) only set its ERR status bit; check them with `GetError`** (or bit 128 of `GetStatus`). `SetVoltage`, `SetCurrent`, and `SetOVP` clamp their argument to the connected model's programmable range (Table 6-2: 20.475/51.188/102.38 V, 5.1188/2.0475/1.0238 A, OVP 22/55/110 V; negative values go to 0), return `ErrInvalidValue` for NaN or ±Inf, and return `ErrUnknownModel` if the model wasn't recognized. `SetMaskRegister` returns an error for a mask above 4095.

**Query methods return raw instrument strings, not parsed values** — `GetV`/`GetI` return the ASCII the supply sends back (e.g. `"5.000"` from VOUT? on a 6632A/33A, `"5.00"` on a 6634A, `"0.5000"` from IOUT?), and `GetStatus`/`GetFault`/`GetAccumulatedStatus` return the register's decimal value as a string. Parse the numeric ones yourself; for the register ones, parse to `uint16` and pass to `DecodeStatus`, which decodes the Status/Accumulated-Status/Fault/Mask bit layout shared by all four (Table 6-4) into condition names like `"CV, NORM"`.

`GetError` and `GetTest` return the instrument's raw error/self-test code as a string — see Table 6-6 (error codes 0-59) and Table 6-7 (self-test codes 0-24, 51) in the manual for what each code means; this package doesn't decode them.

## Known limitations

- **Not safe for concurrent use** — same as the underlying `gpib.Device`.
- **Query responses are raw strings.** No numeric parsing, no error/self-test code lookup table. Keeps the API small; decode on the caller's side.
- **Lightly tested on hardware.** Earlier versions were used and tested lightly with a real supply, and every command was cross-checked against the Operating Manual's command tables. The v0.1.1 changes (programmable-range ceilings, the setting format) and `gpib` v0.1.1's new read path haven't yet been run on an instrument. More bench testing is planned; the open questions are below.
- **`SRQ`/`PON` commands were previously sent with no argument** (`SRQ`, `PON` instead of `SRQ 1`/`SRQ 0`), which the manual's syntax table requires a `DATA` argument for — that would have raised `ERR 20` ("Number Expected") on real hardware. Fixed as `EnableServiceRequest(bool)` / `EnablePowerOnServiceRequest(bool)`.
- **Fixed in v0.1.1:**
  - The voltage and current ceilings were the rated values (20/50/100 V, 5/2/1 A), so a legal setting in the top 2.375% of the programmable range was silently lowered.
  - A NaN reached the supply.
  - An out-of-range mask was clamped to 4095, unmasking every condition.
  - Settings now go out with at most 5 significant digits (the width of Table 6-2's own values), or 4 when 5 digits would exceed the 16-bit mantissa of Table 6-1's DATA range (`7.1234` is sent as `7.123`). A computed `0.1+0.2` is sent as `0.3`, and values below 0.0001 are sent as `0`.
- **Don't send this supply a GPIB device clear** (`gpib.Device.Clear`). On the 6632A/33A/34A it acts as `CLR` and resets voltage, current and OVP to their power-on values (paragraph 6-15). This driver never sends one. (A late reply after a read timeout isn't a problem on a 6634A, which drops unread replies when a new query arrives; see below.)
- **Answered on a 6634A (2026-12-12):**
  - The exact top of the range (`VSET 102.38`, `ISET 1.0238`) is accepted, with no `ERR 42`.
  - Long numbers are accepted too: `VSET 0.30000000000000004` and `VSET 7.1234` both give `ERR 0`. The 4-digit fallback is a margin, not a necessity, on that unit.
  - Reading straight after a query works without polling RDY (50 in a row, no `ERR 8`).
  - An unread reply is dropped when a new query arrives, so a late reply doesn't answer the next query.
  
  The 6632A and 6633A weren't tested.

## License

MIT — see [LICENSE](LICENSE).
