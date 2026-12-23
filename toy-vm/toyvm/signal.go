package toyvm

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
)

// addStream adds sign times a keystream to data. The clock is part of the
// seed, so equal values never look equal.
//
// A linear congruential generator is not real encryption, here or in the real
// thing. BotGuard spells this loop out in bytecode. The toy uses one opcode.
func addStream(data []byte, sign, key, slot int, clock uint32) []byte {
	out := make([]byte, len(data))
	state := (int(clock) ^ key ^ slot) % 65537
	for i, b := range data {
		state = (75*state + 74) % 65537
		out[i] = byte(int(b) + sign*state)
	}
	return out
}

// SealSignal encrypts one value and appends the clock, which the reader needs.
func SealSignal(value any, key, slot int, clock uint32) ([]byte, error) {
	plain, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("seal slot %d: %w", slot, err)
	}
	return binary.BigEndian.AppendUint32(addStream(plain, 1, key, slot, clock), clock), nil
}

// OpenSignal reverses SealSignal and returns the value as JSON.
func OpenSignal(data []byte, key, slot int) (string, error) {
	n := len(data) - 4
	if n < 0 {
		return "", errors.New("signal is shorter than its clock")
	}
	plain := addStream(data[:n], -1, key, slot, binary.BigEndian.Uint32(data[n:]))
	if !json.Valid(plain) {
		return "", errors.New("signal does not open with this key and slot")
	}
	return string(plain), nil
}
