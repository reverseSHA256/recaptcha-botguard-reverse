// Command toy-vm builds a program, breaks its seal, reads it and runs it.
//
//	go run . [seed]
package main

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/reverseSHA256/recaptcha-botguard-reverse/toy-vm/toyvm"
)

func main() {
	log.SetFlags(0)
	seed := uint64(7)
	if len(os.Args) > 1 {
		n, err := strconv.ParseUint(os.Args[1], 10, 64)
		if err != nil {
			log.Fatal("usage: go run . [seed], where seed is a whole number")
		}
		seed = n
	}
	if err := demo(seed); err != nil {
		log.Fatal(err)
	}
}

func demo(seed uint64) error {
	s := toyvm.Build(seed, 2) // collector 2 is switched off
	fmt.Printf("== 1. sealed config, build %d\n%s\n", seed, s.SealedConfig)

	found, config, err := toyvm.Crack(s.SealedConfig)
	if err != nil {
		return err
	}
	configList, err := toyvm.Disassemble(config)
	if err != nil {
		return err
	}
	fmt.Printf("\n== 2. seed %d found by trying all 256. The config program:\n", found)
	for _, in := range configList {
		fmt.Println(in)
	}

	list, err := toyvm.Disassemble(s.Main)
	if err != nil {
		return err
	}
	fmt.Printf("\n== 3. main program: %d bytes, %d instructions. First 12:\n", len(s.Main), len(list))
	for _, in := range list[:12] {
		fmt.Println(in)
	}

	fmt.Println("\n== 4. the same program, folded")
	for _, line := range toyvm.Fold(configList, list) {
		fmt.Println(line)
	}

	window := map[string]any{
		"navigator": map[string]any{"language": "en-GB"},
		"screen":    map[string]any{"width": 1512},
	}
	vm := toyvm.NewVM(window, func() uint32 { return uint32(time.Now().UnixMicro()) })
	if _, err := vm.Run(config); err != nil {
		return err
	}
	signals, err := vm.Run(s.Main)
	if err != nil {
		return err
	}
	fmt.Printf("\n== 5. first run installs. signals: %d\n", len(signals))

	for range 3 {
		if err := vm.Dispatch("click"); err != nil {
			return err
		}
	}
	if signals, err = vm.Run(s.Main); err != nil {
		return err
	}
	fmt.Println("== 6. three clicks happen, then the second run reports:")
	for slot := 1; slot <= len(signals); slot++ {
		data := signals[slot]
		if data == nil {
			fmt.Printf("   slot %d: null (switched off by the config)\n", slot)
			continue
		}
		value, err := toyvm.OpenSignal(data, s.Key, slot)
		if err != nil {
			return err
		}
		fmt.Printf("   slot %d: %-24x opens to %s\n", slot, data, value)
	}
	return nil
}
