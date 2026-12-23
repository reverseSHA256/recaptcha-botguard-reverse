package toyvm

import (
	"errors"
	"fmt"
)

// ErrSteps means a program ran for too long.
var ErrSteps = errors.New("step limit reached")

// function is a value made by NEW_FUNCTION.
type function struct {
	code  []byte
	entry int
	arg   int // carries the argument in and the result out
}

type listener struct {
	event string
	fn    function
}

// VM runs programs. Registers, alphabet and listeners survive between runs.
type VM struct {
	Window   map[string]any // the host: a map here, the browser in real life
	Clock    func() uint32
	MaxSteps int

	regs      map[int]any
	alphabet  string
	listeners []listener
	signals   map[int][]byte
	steps     int
}

// NewVM returns a machine with empty registers.
func NewVM(window map[string]any, clock func() uint32) *VM {
	return &VM{
		Window: window, Clock: clock, MaxSteps: 100_000,
		regs: map[int]any{}, signals: map[int][]byte{},
	}
}

// Run executes code from the top and returns all signals sent so far. A
// collector that is switched off sends nil.
func (m *VM) Run(code []byte) (map[int][]byte, error) {
	return m.signals, m.loop(code, 0)
}

// Dispatch fires an event, long after Run has returned.
func (m *VM) Dispatch(event string) error {
	for _, l := range m.listeners {
		if l.event == event {
			if _, err := m.call(l.fn, event); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *VM) call(fn function, arg any) (any, error) {
	m.regs[fn.arg] = arg
	err := m.loop(fn.code, fn.entry)
	return m.regs[fn.arg], err
}

// loop runs until the end of the code. That is also how a function returns.
func (m *VM) loop(code []byte, ip int) error {
	r := reader{code: code, ip: ip}
	for r.ip < len(code) {
		if m.steps++; m.steps > m.MaxSteps {
			return ErrSteps
		}
		in, err := r.instr()
		if err != nil {
			return err
		}
		next, err := m.exec(in, code)
		if err != nil {
			return fmt.Errorf("0x%04x %s: %w", in.Offset, in.Op, err)
		}
		if next != None {
			r.ip = next
		}
	}
	return nil
}

// exec performs one instruction and returns where to jump, or None.
func (m *VM) exec(in Instr, code []byte) (next int, err error) {
	if in.Target != None && (in.Target < 0 || in.Target > len(code)) {
		return None, errors.New("jump outside the program")
	}
	a := args{list: make([]any, len(in.Args))}
	for i, v := range in.Args {
		if r, ok := v.(Reg); ok {
			v = m.regs[int(r)]
		}
		a.list[i] = v
	}

	var result any
	switch in.Op {
	case LoadConst:
		result = a.any(0)
		if s, ok := result.(string); ok && m.alphabet == "" {
			m.alphabet = s // kept in the machine, not in a register
			return None, a.err
		}
	case StrToB:
		var points []int
		for _, c := range get[string](&a, 0) {
			points = append(points, int(c))
		}
		result = points
	case Xor:
		k := get[int](&a, 1)
		result = each(get[[]int](&a, 0), func(p int) int { return p ^ k })
	case Mod:
		k := get[int](&a, 1)
		if k == 0 { // also when the operand has the wrong type
			return None, errors.Join(a.err, errors.New("modulo zero"))
		}
		result = each(get[[]int](&a, 0), func(p int) int { return p % k })
	case StrDec:
		if result, err = lookup(m.alphabet, get[[]int](&a, 0)); err != nil {
			return None, err
		}
	case GetWindowProp:
		result = m.Window[get[string](&a, 0)]
	case GetProp:
		result = get[map[string]any](&a, 0)[get[string](&a, 1)]
	case Add:
		result = get[int](&a, 0) + get[int](&a, 1)
	case Null:
		result = nil
	case JumpEq:
		if equal(a.any(0), a.any(1)) {
			return in.Target, a.err
		}
		return None, a.err
	case NewFunction:
		a.any(0)
		if a.err != nil {
			return None, a.err
		}
		reg, ok := in.Args[0].(Reg)
		if !ok {
			return None, errors.New("argument is not a register")
		}
		result = function{code, in.Target, int(reg)}
	case Apply:
		fn, arg := get[function](&a, 0), a.any(1)
		if a.err == nil {
			result, err = m.call(fn, arg)
		}
	case Listen:
		l := listener{get[string](&a, 0), get[function](&a, 1)}
		if a.err == nil {
			m.listeners = append(m.listeners, l)
		}
	case Seal:
		value, key, slot := a.any(0), get[int](&a, 1), get[int](&a, 2)
		if a.err == nil {
			result, err = SealSignal(value, key, slot, m.Clock())
		}
	case Send:
		slot := get[int](&a, 0)
		data, _ := a.any(1).([]byte)
		if a.err == nil {
			m.signals[slot] = data
		}
	}
	if err = errors.Join(a.err, err); err != nil {
		return None, err
	}
	if in.Dest != None {
		m.regs[in.Dest] = result
	}
	return None, nil
}

// args reads operands and remembers the first mistake.
type args struct {
	list []any
	err  error
}

func (a *args) any(i int) any {
	if i < len(a.list) {
		return a.list[i]
	}
	if a.err == nil {
		a.err = fmt.Errorf("operand %d is missing", i)
	}
	return nil
}

func get[T any](a *args, i int) T {
	raw := a.any(i)
	v, ok := raw.(T)
	if !ok && a.err == nil {
		a.err = fmt.Errorf("operand %d is %T, want %T", i, raw, v)
	}
	return v
}

func each(points []int, f func(int) int) []int {
	out := make([]int, len(points))
	for i, p := range points {
		out[i] = f(p)
	}
	return out
}

func lookup(alphabet string, points []int) (string, error) {
	out := make([]byte, len(points))
	for i, p := range points {
		if p < 0 || p >= len(alphabet) {
			return "", fmt.Errorf("%d is outside the alphabet", p)
		}
		out[i] = alphabet[p]
	}
	return string(out), nil
}

// equal compares null, numbers and strings. Anything else is never equal.
func equal(x, y any) bool {
	switch x.(type) {
	case nil, int, string:
		return x == y
	}
	return false
}
