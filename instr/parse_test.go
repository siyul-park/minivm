package instr_test

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/siyul-park/minivm/instr"
	"github.com/stretchr/testify/require"
)

const parseLineLimit = 1 << 20

func TestParseI16(t *testing.T) {
	instruction := instr.MustNew(instr.BR, uint64(uint16(-9+1<<16)))
	require.Equal(t, -9, instr.ParseI16(instruction, 1))

	code := []byte{0x00, 0x80, 0xFF, 0x7F}
	require.Equal(t, -32768, instr.ParseI16(code, 0))
	require.Equal(t, 32767, instr.ParseI16(code, 2))
}

func TestParseU16(t *testing.T) {
	code := []byte{0x34, 0x12, 0xFF, 0xFF}
	require.Equal(t, 0x1234, instr.ParseU16(code, 0))
	require.Equal(t, 0xFFFF, instr.ParseU16(code, 2))
}

func TestParseAll(t *testing.T) {
	t.Run("multi-line basic", func(t *testing.T) {
		got, err := instr.ParseAll(strings.NewReader("i32.const 1\ni32.const 2\ni32.add"))
		require.NoError(t, err)
		require.Equal(t, []instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD)}, got)
	})

	t.Run("multi-line blank lines skipped", func(t *testing.T) {
		got, err := instr.ParseAll(strings.NewReader("\ni32.const 1\n\ni32.add\n"))
		require.NoError(t, err)
		require.Equal(t, []instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD)}, got)
	})

	t.Run("multi-line long line", func(t *testing.T) {
		got, err := instr.ParseAll(strings.NewReader("i32.const" + strings.Repeat(" ", 70_000) + "1\n"))
		require.NoError(t, err)
		require.Equal(t, []instr.Instruction{instr.MustNew(instr.I32_CONST, 1)}, got)
	})

	t.Run("multi-line limit", func(t *testing.T) {
		prefix, suffix := "i32.const ", "1"
		line := prefix + strings.Repeat(" ", parseLineLimit-len(prefix)-len(suffix)-1) + suffix
		got, err := instr.ParseAll(strings.NewReader(line))
		require.NoError(t, err)
		require.Equal(t, []instr.Instruction{instr.MustNew(instr.I32_CONST, 1)}, got)
	})

	t.Run("multi-line oversized line", func(t *testing.T) {
		prefix, suffix := "i32.const ", "1"
		line := prefix + strings.Repeat(" ", parseLineLimit+1-len(prefix)-len(suffix)) + suffix
		_, err := instr.ParseAll(strings.NewReader(line))
		require.Error(t, err)
		require.Contains(t, err.Error(), "exceeds maximum allowed size")
	})

	t.Run("multi-line error propagates", func(t *testing.T) {
		_, err := instr.ParseAll(strings.NewReader("i32.const 1\nbad.op\ni32.add"))
		require.Error(t, err)
	})

	t.Run("round-trip with Format", func(t *testing.T) {
		original := []instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD)}
		got, err := instr.ParseAll(strings.NewReader(instr.Format(instr.Marshal(original))))
		require.NoError(t, err)
		require.Equal(t, original, got)
	})

	t.Run("round-trip br_table", func(t *testing.T) {
		original := []instr.Instruction{instr.MustNew(instr.BR_TABLE, 2, 0, 1, 0)}
		got, err := instr.ParseAll(strings.NewReader(instr.Format(instr.Marshal(original))))
		require.NoError(t, err)
		require.Equal(t, original, got)
	})

	t.Run("label forward reference", func(t *testing.T) {
		got, err := instr.ParseAll(strings.NewReader("br done\nnop\ndone:\nreturn"))
		require.NoError(t, err)
		require.Equal(t, []instr.Instruction{
			instr.MustNew(instr.BR, uint64(uint16(1))),
			instr.MustNew(instr.NOP),
			instr.MustNew(instr.RETURN),
		}, got)
	})

	t.Run("label backward reference", func(t *testing.T) {
		got, err := instr.ParseAll(strings.NewReader("loop:\nnop\nbr loop"))
		require.NoError(t, err)
		require.Equal(t, []instr.Instruction{
			instr.MustNew(instr.NOP),
			instr.MustNew(instr.BR, uint64(uint16(-4+1<<16))),
		}, got)
	})

	t.Run("invalid branch operand names its instruction operand", func(t *testing.T) {
		_, err := instr.ParseAll(strings.NewReader("br_if @oops"))
		require.EqualError(t, err, `line 1: br_if: operand 0: invalid branch operand "@oops"`)
		_, err = instr.ParseAll(strings.NewReader("br_table 1 a @oops\na:"))
		require.EqualError(t, err, `line 1: br_table: operand 2: invalid branch operand "@oops"`)
	})

	t.Run("br_if label", func(t *testing.T) {
		got, err := instr.ParseAll(strings.NewReader("br_if done\nnop\ndone:\nreturn"))
		require.NoError(t, err)
		require.Equal(t, []instr.Instruction{
			instr.MustNew(instr.BR_IF, uint64(uint16(1))),
			instr.MustNew(instr.NOP),
			instr.MustNew(instr.RETURN),
		}, got)
	})

	t.Run("br_table labels", func(t *testing.T) {
		got, err := instr.ParseAll(strings.NewReader(
			"br_table 0x02 case0 case1 def\ncase0:\nnop\ncase1:\nnop\ndef:\nreturn"))
		require.NoError(t, err)
		require.Equal(t, []instr.Instruction{
			instr.MustNew(instr.BR_TABLE, 2, uint64(0), uint64(1), uint64(2)),
			instr.MustNew(instr.NOP),
			instr.MustNew(instr.NOP),
			instr.MustNew(instr.RETURN),
		}, got)
	})

	t.Run("resume labels", func(t *testing.T) {
		got, err := instr.ParseAll(strings.NewReader(
			"resume 2 0x0001 0x0003 2 Lyield Lawait\nreturn\nLyield:\nnop\nLawait:\nreturn"))
		require.NoError(t, err)
		require.Equal(t, []instr.Instruction{
			instr.MustNew(instr.RESUME, 2, 1, 3, 2, 1, 2),
			instr.MustNew(instr.RETURN),
			instr.MustNew(instr.NOP),
			instr.MustNew(instr.RETURN),
		}, got)
	})

	t.Run("resume without clauses", func(t *testing.T) {
		got, err := instr.ParseAll(strings.NewReader("resume_throw 0 0\nreturn"))
		require.NoError(t, err)
		require.Equal(t, []instr.Instruction{instr.MustNew(instr.RESUME_THROW, 0, 0), instr.MustNew(instr.RETURN)}, got)
	})

	t.Run("resume rejects a malformed clause list", func(t *testing.T) {
		for _, text := range []string{
			"resume\n",
			"resume 2 1\n",
			"resume 1 1\n",
			"resume 1 1 1\n",
			"resume 1 1 2 L\nL:\nreturn",
			"resume 1 1 1 L extra\nL:\nreturn",
		} {
			_, err := instr.ParseAll(strings.NewReader(text))
			require.Error(t, err, text)
		}
	})

	t.Run("resume round-trips through Format", func(t *testing.T) {
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop).Resume([]uint64{0}, done).Emit(instr.RETURN).Bind(done).Emit(instr.NOP).Br(loop)
		original, err := b.Assemble()
		require.NoError(t, err)

		got, err := instr.ParseAll(strings.NewReader(instr.Format(instr.Marshal(original))))
		require.NoError(t, err)
		require.Equal(t, original, got)
	})

	t.Run("br_table mixes numeric and label operands", func(t *testing.T) {
		got, err := instr.ParseAll(strings.NewReader("br_table 0x01 case0 0x0004\ncase0:\nnop\nreturn"))
		require.NoError(t, err)
		require.Equal(t, []instr.Instruction{
			instr.MustNew(instr.BR_TABLE, 1, uint64(0), uint64(4)),
			instr.MustNew(instr.NOP),
			instr.MustNew(instr.RETURN),
		}, got)
	})

	t.Run("br_table rejects a count wider than the operands supplied", func(t *testing.T) {
		// A count near the top of uint64 wraps negative when narrowed to int,
		// which used to satisfy the arity check and under-allocate the operand
		// slice, panicking inside New instead of returning an error.
		_, err := instr.ParseAll(strings.NewReader("br_table 0xFFFFFFFFFFFFFFFF\n"))
		require.Error(t, err)
		require.Contains(t, err.Error(), "br_table")

		_, err = instr.ParseAll(strings.NewReader("br_table 0x05 0x0000\n"))
		require.Error(t, err)
	})

	t.Run("round-trip labeled loop with Format", func(t *testing.T) {
		b := instr.NewBuilder()
		loop := b.Label()
		b.Bind(loop).Emit(instr.NOP).BrIf(loop).Emit(instr.RETURN)
		original, err := b.Assemble()
		require.NoError(t, err)

		got, err := instr.ParseAll(strings.NewReader(instr.Format(instr.Marshal(original))))
		require.NoError(t, err)
		require.Equal(t, original, got)
	})

	t.Run("undefined label", func(t *testing.T) {
		_, err := instr.ParseAll(strings.NewReader("br missing\nreturn"))
		require.ErrorIs(t, err, instr.ErrUnboundLabel)
		require.Contains(t, err.Error(), "line 1")
		require.Contains(t, err.Error(), `"missing"`)
	})

	t.Run("first reference to an undefined label", func(t *testing.T) {
		got, err := instr.ParseAll(strings.NewReader("known:\nbr known\nbr_table 1 known missing\nbr missing\n"))
		require.Nil(t, got)
		require.ErrorIs(t, err, instr.ErrUnboundLabel)
		require.EqualError(t, err, `line 3: unbound label: "missing"`)
	})

	t.Run("range error after multiple symbolic and numeric targets", func(t *testing.T) {
		listing := "br near\nnear:\nbr_table 2 near 0 far\n" + strings.Repeat("nop\n", math.MaxInt16+1) + "far:\n"
		got, err := instr.ParseAll(strings.NewReader(listing))
		require.Nil(t, got)
		require.ErrorIs(t, err, instr.ErrOffsetRange)
		require.EqualError(t, err, `line 3: branch offset out of range: "far"`)
	})

	t.Run("backward range error after a valid target", func(t *testing.T) {
		listing := "start:\n" + strings.Repeat("nop\n", math.MaxInt16) + "near:\nbr_table 1 near start\n"
		got, err := instr.ParseAll(strings.NewReader(listing))
		require.Nil(t, got)
		require.ErrorIs(t, err, instr.ErrOffsetRange)
		require.EqualError(t, err, "line 32770: branch offset out of range: \"start\"")
	})

	t.Run("duplicate label", func(t *testing.T) {
		_, err := instr.ParseAll(strings.NewReader("loop:\nnop\nloop:\nreturn"))
		require.ErrorIs(t, err, instr.ErrDuplicateLabel)
		require.Contains(t, err.Error(), "line 3")
		require.Contains(t, err.Error(), `"loop"`)
	})

	t.Run("branch offset out of i16 range", func(t *testing.T) {
		var sb strings.Builder
		sb.WriteString("br far\n")
		for i := 0; i < math.MaxInt16+1; i++ {
			sb.WriteString("nop\n")
		}
		sb.WriteString("far:\nreturn")

		_, err := instr.ParseAll(strings.NewReader(sb.String()))
		require.ErrorIs(t, err, instr.ErrOffsetRange)
		require.Contains(t, err.Error(), "line 1")
		require.Contains(t, err.Error(), `"far"`)
	})
}

func TestParse(t *testing.T) {
	tests := []struct {
		line    string
		want    instr.Instruction
		wantErr bool
	}{
		{
			line: "nop",
			want: instr.MustNew(instr.NOP),
		},
		{
			line: "i32.const 0x0000002a",
			want: instr.MustNew(instr.I32_CONST, 42),
		},
		{
			line: "i32.const 42",
			want: instr.MustNew(instr.I32_CONST, 42),
		},
		{
			line: "i32.const -1",
			want: instr.MustNew(instr.I32_CONST, 0xFFFFFFFF), // int32(-1) bit pattern
		},
		{
			line: "i64.const 0x000000000000002a",
			want: instr.MustNew(instr.I64_CONST, 42),
		},
		{
			line: "f32.const 0x3F800000",
			want: instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1.0))),
		},
		{
			line: "f32.const 1.0",
			want: instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1.0))),
		},
		{
			line: "f64.const 3.14",
			want: instr.MustNew(instr.F64_CONST, math.Float64bits(3.14)),
		},
		{
			line: "i32.add",
			want: instr.MustNew(instr.I32_ADD),
		},
		{
			line: "br 0x0005",
			want: instr.MustNew(instr.BR, 5),
		},
		{
			line: "br 5",
			want: instr.MustNew(instr.BR, 5),
		},
		{
			line: "local.get 0x02",
			want: instr.MustNew(instr.LOCAL_GET, 2),
		},
		{
			line: "closure.new",
			want: instr.MustNew(instr.CLOSURE_NEW),
		},
		{
			line: "upval.get 0x01",
			want: instr.MustNew(instr.UPVAL_GET, 1),
		},
		{
			line: "string.iter 0x0001",
			want: instr.MustNew(instr.STRING_ITER, 1),
		},
		{
			line: "array.iter 0x0002",
			want: instr.MustNew(instr.ARRAY_ITER, 2),
		},
		{
			line: "cont.new",
			want: instr.MustNew(instr.CONT_NEW),
		},
		{
			line: "suspend 0x0003",
			want: instr.MustNew(instr.SUSPEND, 3),
		},
		{
			line: "resume 0x00 0x00",
			want: instr.MustNew(instr.RESUME, 0, 0),
		},
		{
			line: "resume 0x02 0x0001 0x0003 0x02 0x0004 0xFFFE",
			want: instr.MustNew(instr.RESUME, 2, 1, 3, 2, 4, 0xFFFE),
		},
		{
			line: "resume_throw 0x01 0x0000 0x01 0x0002",
			want: instr.MustNew(instr.RESUME_THROW, 1, 0, 1, 2),
		},
		{
			line: "br_table 0x02 0x0000 0x0001 0x0000",
			want: instr.MustNew(instr.BR_TABLE, 2, 0, 1, 0),
		},
		{
			line: "br_table 0x00 0x0000",
			want: instr.MustNew(instr.BR_TABLE, 0, 0),
		},
		{
			line: "0000:\ti32.const 0x00000001",
			want: instr.MustNew(instr.I32_CONST, 1),
		},
		{
			line: "0010:   i32.add",
			want: instr.MustNew(instr.I32_ADD),
		},
		{
			line: "",
			want: nil,
		},
		{
			line: "   ",
			want: nil,
		},
		{
			line:    "i32.unknown",
			wantErr: true,
		},
		{
			line:    "i32.const",
			wantErr: true,
		},
		{
			line:    "nop 0x01",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(strconv.Quote(tt.line), func(t *testing.T) {
			got, err := instr.Parse(tt.line)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestParseAt(t *testing.T) {
	tests := []struct {
		line    string
		ip      int
		want    instr.Instruction
		targets []int
		wantErr bool
	}{
		{line: "br @8", ip: 5, want: instr.MustNew(instr.BR, 0), targets: []int{8}},
		{line: "br_if @0x0010", ip: 5, want: instr.MustNew(instr.BR_IF, 8), targets: []int{16}},
		{line: "0005:\tbr_if @8", ip: 5, want: instr.MustNew(instr.BR_IF, 0), targets: []int{8}},
		{line: "br @0", ip: 5, want: instr.MustNew(instr.BR, 0xFFF8), targets: []int{0}},
		{line: "br_table 1 @20 @10", ip: 2, want: instr.MustNew(instr.BR_TABLE, 1, 12, 2), targets: []int{20, 10}},
		{line: "resume 1 7 1 @20", ip: 2, want: instr.MustNew(instr.RESUME, 1, 7, 1, 11), targets: []int{20}},
		{line: "resume 1 @7 1 @20", ip: 2, wantErr: true},
		{line: "br 3", ip: 5, want: instr.MustNew(instr.BR, 3), targets: []int{11}},
		{line: "br @0x10000", ip: 0, wantErr: true},
		{line: "br @0x100000005", ip: 0, wantErr: true},
		{line: "br @8", ip: -1, wantErr: true},
		{line: "br_table @1 @2 @3", ip: 0, wantErr: true},
		{line: "local.get @1", ip: 0, wantErr: true},
		{line: "br @x", ip: 0, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(strconv.Quote(tt.line), func(t *testing.T) {
			got, err := instr.ParseAt(tt.line, tt.ip)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)

			code := append(make([]byte, tt.ip), got...)
			require.Equal(t, tt.targets, instr.Targets(code, tt.ip))
		})
	}
}

func FuzzParse(f *testing.F) {
	f.Add("i32.const 42")
	f.Add("br_table 0x02 0x0000 0x0001 0x0000")
	f.Add("invalid")

	f.Fuzz(func(t *testing.T, line string) {
		if len(line) > 4096 {
			t.Skip()
		}
		inst, err := instr.Parse(line)
		if err != nil || inst == nil {
			return
		}
		roundTrip, err := instr.Parse(inst.String())
		require.NoError(t, err)
		require.Equal(t, inst, roundTrip)
	})
}

// FuzzParseAll drives whole listings, including malformed ones. Parse covers a
// single line and FuzzFormatRoundTrip only ever feeds ParseAll well-formed
// Format output, so neither reaches the label table or the br_table count that
// only ParseAll interprets. Text is a trust boundary: a bad listing must be an
// error, never a panic.
func FuzzParseAll(f *testing.F) {
	f.Add("i32.const 42\nnop\n")
	f.Add("loop:\n\tbr loop\n")
	f.Add("br_if done\ndone:\n\tnop\n")
	f.Add("br_table 0x02 case0 case1 fallback\ncase0:\ncase1:\nfallback:\n\tnop\n")
	f.Add("br_table 0xFFFFFFFFFFFFFFFF\n")
	f.Add("dup:\ndup:\n\tnop\n")
	f.Add("br missing\n")

	f.Fuzz(func(t *testing.T, listing string) {
		if len(listing) > 4096 {
			t.Skip()
		}
		instrs, err := instr.ParseAll(strings.NewReader(listing))
		if err != nil {
			require.Nil(t, instrs)
			return
		}
		// Anything ParseAll accepts must re-render and re-parse to the same code.
		code := instr.Marshal(instrs)
		again, err := instr.ParseAll(strings.NewReader(instr.Format(code)))
		require.NoError(t, err)
		require.Equal(t, code, instr.Marshal(again))
	})
}
