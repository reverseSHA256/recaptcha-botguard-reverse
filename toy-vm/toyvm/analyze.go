package toyvm

import (
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
)

// Crack opens a sealed config without the seed. It tries all 256. A wrong seed
// stops decoding almost at once, so the format itself confirms the right one.
func Crack(sealed string) (seed byte, code []byte, err error) {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return 0, nil, err
	}
	for s := range 256 {
		code := seal(raw, byte(s)) // XOR undoes itself
		list, err := Disassemble(code)
		if err != nil || len(list) == 0 {
			continue
		}
		if !slices.ContainsFunc(list, func(in Instr) bool { return in.Op != LoadConst }) {
			return byte(s), code, nil
		}
	}
	return 0, nil, errors.New("no seed gives a valid program")
}

// Fold makes a listing readable. It collapses each five-instruction string to
// one line and gives jump targets names. Nothing is executed.
func Fold(config, main []Instr) []string {
	f := folder{known: map[int]any{}, labels: labelTargets(main)}
	for _, in := range config {
		if in.Op != LoadConst || len(in.Args) == 0 {
			continue
		}
		if s, ok := in.Args[0].(string); ok && f.alphabet == "" {
			f.alphabet = s
			continue
		}
		f.known[in.Dest] = in.Args[0]
	}
	for _, in := range main {
		if l, ok := f.labels[in.Offset]; ok {
			f.flush()
			f.lines = append(f.lines, l+":")
		}
		f.add(in)
	}
	f.flush()
	// A label may name the end of the program, where no instruction is.
	if len(main) > 0 {
		last := main[len(main)-1]
		if l, ok := f.labels[last.Offset+len(last.Encode())]; ok {
			f.lines = append(f.lines, l+":")
		}
	}
	return f.lines
}

func labelTargets(code []Instr) map[int]string {
	var targets []int
	for _, in := range code {
		if in.Target != None {
			targets = append(targets, in.Target)
		}
	}
	slices.Sort(targets)
	labels := map[int]string{}
	for i, t := range slices.Compact(targets) {
		labels[t] = fmt.Sprintf("L%d", i)
	}
	return labels
}

type folder struct {
	alphabet string
	known    map[int]any // registers whose value is certain
	labels   map[int]string
	pending  []Instr // parts of a string that has not reached its STR_DEC
	lines    []string
}

// flush prints pending instructions unchanged. They were not a string.
func (f *folder) flush() {
	for _, in := range f.pending {
		f.lines = append(f.lines, in.String())
	}
	f.pending = nil
}

func (f *folder) add(in Instr) {
	value, isPart := f.eval(in)
	if in.Dest != None {
		if value == nil {
			delete(f.known, in.Dest) // overwritten with something unknown
		} else {
			f.known[in.Dest] = value
		}
	}
	if isPart {
		f.pending = append(f.pending, in)
		return
	}
	if text, ok := value.(string); ok && in.Op == StrDec {
		start := in.Offset
		if len(f.pending) > 0 {
			start = f.pending[0].Offset
		}
		f.pending = nil
		f.lines = append(f.lines, fmt.Sprintf("0x%04x:  %-16s R%d, %q", start, "STRING", in.Dest, text))
		return
	}
	f.flush()
	f.lines = append(f.lines, in.format(f.labels[in.Target]))
}

// eval works out an instruction's result if it belongs to the string idiom.
// isPart is true for the first four of the five instructions.
func (f *folder) eval(in Instr) (value any, isPart bool) {
	arg := func(i int) any {
		if i >= len(in.Args) {
			return nil
		}
		if r, ok := in.Args[i].(Reg); ok {
			return f.known[int(r)]
		}
		return in.Args[i]
	}
	points, _ := arg(0).([]int)
	key, hasKey := arg(1).(int)
	switch in.Op {
	case LoadConst:
		_, isText := arg(0).(string)
		return arg(0), isText
	case StrToB:
		if s, ok := arg(0).(string); ok {
			for _, c := range s {
				points = append(points, int(c))
			}
			return points, true
		}
	case Xor:
		if points != nil && hasKey {
			return each(points, func(p int) int { return p ^ key }), true
		}
	case Mod:
		if points != nil && hasKey && key != 0 {
			return each(points, func(p int) int { return p % key }), true
		}
	case StrDec:
		if s, err := lookup(f.alphabet, points); points != nil && err == nil {
			return s, false
		}
	}
	return nil, false
}
