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

`New` opens the supply and identifies it via `ID?`; it fails with an error wrapping `ErrUnknownModel` if the response isn't a recognized 6632A/33A/34A. Every setter (`SetVoltage`, `SetCurrent`, `SetOVP`, `SetOCP`, `SetOutput`, `SetMaskRegister`, `EnableServiceRequest`, `EnablePowerOnServiceRequest`, `ResetOVPandOCP`, `ResetSettingsToPowerOn`) sends its command over GPIB and returns any resulting `error` — nothing is printed or swallowed. `SetVoltage`, `SetCurrent`, and `SetOVP` clamp their argument to the connected model's range (Table 6-2) and return `ErrUnknownModel` if the model wasn't recognized.

**Query methods return raw instrument strings, not parsed values** — `GetV`/`GetI` return the ASCII the supply sends back (e.g. `"5.0000"`), and `GetStatus`/`GetFault`/`GetAccumulatedStatus` return the register's decimal value as a string. Parse the numeric ones yourself; for the register ones, parse to `uint16` and pass to `DecodeStatus`, which decodes the Status/Accumulated-Status/Fault/Mask bit layout shared by all four (Table 6-4) into condition names like `"CV, NORM"`.

`GetError` and `GetTest` return the instrument's raw error/self-test code as a string — see Table 6-6 (error codes 0-59) and Table 6-7 (self-test codes 0-24, 51) in the manual for what each code means; this package doesn't decode them.

## Known limitations

- **Not safe for concurrent use** — same as the underlying `gpib.Device`.
- **Query responses are raw strings.** No numeric parsing, no error/self-test code lookup table. Keeps the API small; decode on the caller's side.
- **Not hardware-verified in this exact form.** The GPIB layer's error handling (the `ibsta`-based fix in `gpib`) has been confirmed working against real hardware, and this driver's commands were cross-checked against the Operating Manual's command table — but the error-return refactor here (every Set*/New now returns `error` instead of printing) hasn't itself been exercised against an instrument yet.
- **`SRQ`/`PON` commands were previously sent with no argument** (`SRQ`, `PON` instead of `SRQ 1`/`SRQ 0`), which the manual's syntax table requires a `DATA` argument for — that would have raised `ERR 10` ("Number Expected") on real hardware. Fixed as `EnableServiceRequest(bool)` / `EnablePowerOnServiceRequest(bool)`.

## License

MIT — see [LICENSE](LICENSE).
