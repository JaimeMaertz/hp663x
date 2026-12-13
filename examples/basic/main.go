// Command basic demonstrates opening an HP 6632A/33A/34A power supply,
// setting an output, and reading it back.
package main

import (
	"errors"
	"fmt"
	"log"
	"strconv"

	"github.com/JaimeMaertz/hp663x"
)

func main() {
	ps, err := hp663x.New("supply", 5)
	if err != nil {
		if errors.Is(err, hp663x.ErrUnknownModel) {
			log.Fatalf("open: unrecognized supply model: %v", err)
		}
		log.Fatalf("open: %v", err)
	}
	defer ps.Close()

	fmt.Println("Model:", ps.GetModel())

	if err := ps.SetVoltage(5); err != nil {
		log.Fatalf("set voltage: %v", err)
	}
	if err := ps.SetCurrent(0.5); err != nil {
		log.Fatalf("set current: %v", err)
	}
	if err := ps.SetOutput(true); err != nil {
		log.Fatalf("set output: %v", err)
	}

	vout, err := ps.GetV()
	if err != nil {
		log.Fatalf("get voltage: %v", err)
	}
	iout, err := ps.GetI()
	if err != nil {
		log.Fatalf("get current: %v", err)
	}
	fmt.Printf("Vout = %s, Iout = %s\n", vout, iout)

	status, err := ps.GetStatus()
	if err != nil {
		log.Fatalf("get status: %v", err)
	}
	raw, err := strconv.ParseUint(status, 10, 16)
	if err != nil {
		log.Fatalf("parse status %q: %v", status, err)
	}
	fmt.Println("Status:", hp663x.DecodeStatus(uint16(raw)))
}
