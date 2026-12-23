// Package toyvm is a small bytecode VM that shows how BotGuard-style
// obfuscation works.
//
// Opcode numbers, tags, keys and wire format are invented for this repo. It
// cannot read real BotGuard programs or produce a reCAPTCHA token.
package toyvm

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Op is an opcode.
type Op int

const (
	LoadConst Op = iota + 1
	StrToB
	Xor
	Mod
	StrDec
	GetWindowProp
	GetProp
	Add
	Null
	JumpEq
	NewFunction
	Apply
	Send
	Listen
	Seal
)

var opNames = map[Op]string{
	LoadConst: "LOAD_CONST", StrToB: "STR_TO_B", Xor: "XOR", Mod: "MOD",
	StrDec: "STR_DEC", GetWindowProp: "GET_WINDOW_PROP", GetProp: "GET_PROP",
	Add: "ADD", Null: "NULL", JumpEq: "JE", NewFunction: "NEW_FUNCTION",
	Apply: "APPLY", Send: "SEND", Listen: "LISTEN", Seal: "SEAL",
}

func (o Op) String() string { return opNames[o] }

// hasTarget reports whether the instruction carries a jump distance.
func (o Op) hasTarget() bool { return o == JumpEq || o == NewFunction }

// Tags that introduce a field.
const (
	tagReg  = 0x01
	tagInt  = 0x02
	tagStr  = 0x03
	tagDest = 0xd0
)

// None marks a missing destination or target.
const None = -1

// ErrDecode is wrapped by every error about malformed bytecode.
var ErrDecode = errors.New("bad bytecode")

// Reg is an operand that names a register.
type Reg int

func (r Reg) String() string { return "R" + strconv.Itoa(int(r)) }

// Instr is one instruction. Args holds Reg, int or string values.
type Instr struct {
	Offset int
	Op     Op
	Dest   int // register, or None
	Args   []any
	Target int // absolute byte offset, or None
}

func (in Instr) String() string {
	target := ""
	if in.Target != None {
		target = fmt.Sprintf("0x%04x", in.Target)
	}
	return in.format(target)
}

// format renders the instruction with the given name for its jump target.
func (in Instr) format(target string) string {
	var parts []string
	if in.Dest != None {
		parts = append(parts, Reg(in.Dest).String())
	}
	for _, a := range in.Args {
		if s, ok := a.(string); ok {
			parts = append(parts, strconv.QuoteToASCII(s))
		} else {
			parts = append(parts, fmt.Sprint(a))
		}
	}
	if target != "" {
		parts = append(parts, "-> "+target)
	}
	line := fmt.Sprintf("0x%04x:  %-16s %s", in.Offset, in.Op, strings.Join(parts, ", "))
	return strings.TrimRight(line, " ")
}

// Encode returns the instruction's bytes. Jump distances depend on Offset.
func (in Instr) Encode() []byte {
	var args []byte
	for _, a := range in.Args {
		switch v := a.(type) {
		case Reg:
			args = binary.AppendUvarint(append(args, tagReg), uint64(v))
		case int:
			args = binary.AppendUvarint(append(args, tagInt), uint64(v))
		case string:
			args = binary.AppendUvarint(append(args, tagStr), uint64(len(v)))
			args = append(args, v...)
		default:
			panic(fmt.Sprintf("toyvm: cannot encode operand %T", a))
		}
	}
	out := binary.AppendUvarint([]byte{byte(len(in.Args))}, uint64(in.Op))
	if in.Dest != None {
		out = binary.AppendUvarint(append(out, tagDest), uint64(in.Dest))
	}
	if in.Op.hasTarget() {
		// Relative to the end of the instruction, so code can move as a block.
		end := in.Offset + len(out) + 4 + len(args)
		out = binary.LittleEndian.AppendUint32(out, uint32(int32(in.Target-end)))
	}
	return append(out, args...)
}

// reader walks bytecode. The first error sticks, and later reads return zero.
type reader struct {
	code []byte
	ip   int
	err  error
}

func (r *reader) fail(format string, args ...any) {
	if r.err == nil {
		r.err = fmt.Errorf("%w: %s", ErrDecode, fmt.Sprintf(format, args...))
	}
}

func (r *reader) take(n int) []byte {
	if r.err == nil && (n < 0 || n > len(r.code)-r.ip) {
		r.fail("program ends inside an instruction at 0x%04x", r.ip)
	}
	if r.err != nil {
		return nil
	}
	r.ip += n
	return r.code[r.ip-n : r.ip]
}

func (r *reader) byte() byte {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) varint() int {
	if r.err != nil {
		return 0
	}
	v, n := binary.Uvarint(r.code[r.ip:])
	if n <= 0 || v > 1<<53 {
		r.fail("bad varint at 0x%04x", r.ip)
		return 0
	}
	r.ip += n
	return int(v)
}

func (r *reader) arg() any {
	switch tag := r.byte(); tag {
	case tagReg:
		return Reg(r.varint())
	case tagInt:
		return r.varint()
	case tagStr:
		s := r.take(r.varint())
		if !utf8.Valid(s) {
			r.fail("string is not UTF-8")
		}
		return string(s)
	default:
		r.fail("unknown operand tag 0x%02x", tag)
		return nil
	}
}

func (r *reader) instr() (Instr, error) {
	in := Instr{Offset: r.ip, Dest: None, Target: None}
	argc := int(r.byte())
	in.Op = Op(r.varint())
	if _, known := opNames[in.Op]; !known {
		r.fail("unknown opcode %d at 0x%04x", int(in.Op), in.Offset)
	}
	// The destination is optional. Read it unconditionally and the stream desyncs.
	// JE never has one, and its distance may start with the same byte as the tag.
	if r.err == nil && in.Op != JumpEq && r.ip < len(r.code) && r.code[r.ip] == tagDest {
		r.ip++
		in.Dest = r.varint()
	}
	var dist int
	if in.Op.hasTarget() {
		if b := r.take(4); b != nil {
			dist = int(int32(binary.LittleEndian.Uint32(b)))
		}
	}
	for i := 0; i < argc && r.err == nil; i++ {
		in.Args = append(in.Args, r.arg())
	}
	if in.Op.hasTarget() {
		in.Target = r.ip + dist
	}
	return in, r.err
}

// Disassemble lists every instruction in byte order. It follows no jumps.
func Disassemble(code []byte) ([]Instr, error) {
	r := reader{code: code}
	var out []Instr
	for r.ip < len(code) {
		in, err := r.instr()
		if err != nil {
			return out, err
		}
		out = append(out, in)
	}
	return out, nil
}
