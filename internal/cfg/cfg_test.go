package cfg_test

import (
	"testing"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/cfg"
	"github.com/stretchr/testify/require"
)

func TestEnds(t *testing.T) {
	tests := []struct {
		op          instr.Opcode
		ends, falls bool
	}{
		{op: instr.NOP, falls: true},
		{op: instr.CALL, falls: true},
		{op: instr.UNREACHABLE, ends: true},
		{op: instr.RETURN, ends: true},
		{op: instr.RETURN_CALL, ends: true},
		{op: instr.THROW, ends: true},
		{op: instr.BR, ends: true},
		{op: instr.BR_TABLE, ends: true},
		{op: instr.BR_IF, ends: true, falls: true},
		{op: instr.RESUME, ends: true, falls: true},
		{op: instr.RESUME_THROW, ends: true, falls: true},
	}
	for _, tt := range tests {
		t.Run(instr.TypeOf(tt.op).Mnemonic, func(t *testing.T) {
			ends, falls := cfg.Ends(tt.op)

			require.Equal(t, tt.ends, ends)
			require.Equal(t, tt.falls, falls)
		})
	}
}

func TestNew(t *testing.T) {
	back := uint64(uint16(1<<16 - 9))
	tests := []struct {
		name     string
		code     []instr.Instruction
		handlers []instr.Handler
		blocks   []cfg.Block
		exit     int
	}{
		{
			name:   "empty code is one empty block",
			blocks: []cfg.Block{{}},
			exit:   -1,
		},
		{
			name:   "straight-line code is one block",
			code:   []instr.Instruction{instr.MustNew(instr.NOP), instr.MustNew(instr.NOP)},
			blocks: []cfg.Block{{End: 2, Last: 1}},
			exit:   -1,
		},
		{
			name:   "unreachable at the end has no exit",
			code:   []instr.Instruction{instr.MustNew(instr.UNREACHABLE)},
			blocks: []cfg.Block{{End: 1}},
			exit:   -1,
		},
		{
			name:   "return_call ends its block",
			code:   []instr.Instruction{instr.MustNew(instr.RETURN_CALL), instr.MustNew(instr.I32_CONST, 1)},
			blocks: []cfg.Block{{End: 1}, {Start: 1, End: 6, Last: 1}},
			exit:   -1,
		},
		{
			name: "br skips dead code",
			code: []instr.Instruction{instr.MustNew(instr.BR, 5), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2)},
			blocks: []cfg.Block{
				{End: 3, Succs: []int{2}},
				{Start: 3, End: 8, Last: 3, Succs: []int{2}},
				{Start: 8, End: 13, Last: 8, Preds: []int{0, 1}},
			},
			exit: -1,
		},
		{
			name: "br_if names its target before the fall-through",
			code: []instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.BR_IF, 5), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 3)},
			blocks: []cfg.Block{
				{End: 8, Last: 5, Succs: []int{2, 1}},
				{Start: 8, End: 13, Last: 8, Succs: []int{2}, Preds: []int{0}},
				{Start: 13, End: 18, Last: 13, Preds: []int{0, 1}},
			},
			exit: -1,
		},
		{
			name: "br_if to the next instruction names it twice",
			code: []instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.BR_IF, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 3)},
			blocks: []cfg.Block{
				{End: 8, Last: 5, Succs: []int{1, 1}},
				{Start: 8, End: 18, Last: 13, Preds: []int{0}},
			},
			exit: -1,
		},
		{
			name: "br_table keeps a target named twice",
			code: []instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.BR_TABLE, 2, 5, 5, 5), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 3)},
			blocks: []cfg.Block{
				{End: 13, Last: 5, Succs: []int{2, 2, 2}},
				{Start: 13, End: 18, Last: 13, Succs: []int{2}},
				{Start: 18, End: 23, Last: 18, Preds: []int{0, 1}},
			},
			exit: -1,
		},
		{
			name: "br_table loops on itself",
			code: []instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.BR_TABLE, 1, uint64(uint16(1<<16-11)), 0), instr.MustNew(instr.I32_CONST, 2)},
			blocks: []cfg.Block{
				{End: 11, Last: 5, Succs: []int{0, 1}, Preds: []int{0}},
				{Start: 11, End: 16, Last: 11, Preds: []int{0}},
			},
			exit: -1,
		},
		{
			name: "a backward br loops",
			code: []instr.Instruction{instr.MustNew(instr.NOP), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.BR, back)},
			blocks: []cfg.Block{
				{End: 9, Last: 6, Succs: []int{0}, Preds: []int{0}},
			},
			exit: -1,
		},
		{
			name: "a backward br_if loops and falls through",
			code: []instr.Instruction{instr.MustNew(instr.NOP), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.BR_IF, back), instr.MustNew(instr.I32_CONST, 2)},
			blocks: []cfg.Block{
				{End: 9, Last: 6, Succs: []int{0, 1}, Preds: []int{0}},
				{Start: 9, End: 14, Last: 9, Preds: []int{0}},
			},
			exit: -1,
		},
		{
			name: "a branch to the end reaches the exit",
			code: []instr.Instruction{instr.MustNew(instr.BR, 1), instr.MustNew(instr.NOP)},
			blocks: []cfg.Block{
				{End: 3, Succs: []int{2}},
				{Start: 3, End: 4, Last: 3},
				{Start: 4, End: 4, Last: 4, Preds: []int{0}},
			},
			exit: 2,
		},
		{
			name: "a last br_if falls through to the exit",
			code: []instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.BR_IF, uint64(uint16(1<<16-8)))},
			blocks: []cfg.Block{
				{End: 8, Last: 5, Succs: []int{0, 1}, Preds: []int{0}},
				{Start: 8, End: 8, Last: 8, Preds: []int{0}},
			},
			exit: 1,
		},
		{
			name: "resume names its clauses before the fall-through",
			code: []instr.Instruction{
				instr.MustNew(instr.RESUME, 2, 0, 1, 2, 1, 2),
				instr.MustNew(instr.RETURN), instr.MustNew(instr.RETURN), instr.MustNew(instr.RETURN),
			},
			blocks: []cfg.Block{
				{End: 11, Succs: []int{2, 3, 1}},
				{Start: 11, End: 12, Last: 11, Preds: []int{0}},
				{Start: 12, End: 13, Last: 12, Preds: []int{0}},
				{Start: 13, End: 14, Last: 13, Preds: []int{0}},
			},
			exit: -1,
		},
		{
			name: "resume_throw without clauses only falls through",
			code: []instr.Instruction{instr.MustNew(instr.RESUME_THROW, 0, 0), instr.MustNew(instr.RETURN)},
			blocks: []cfg.Block{
				{End: 3, Succs: []int{1}},
				{Start: 3, End: 4, Last: 3, Preds: []int{0}},
			},
			exit: -1,
		},
		{
			name:     "handler boundaries start blocks without edges of their own",
			code:     []instr.Instruction{instr.MustNew(instr.NOP), instr.MustNew(instr.THROW), instr.MustNew(instr.RETURN)},
			handlers: []instr.Handler{{Start: 1, End: 2, Catch: 2}},
			blocks: []cfg.Block{
				{End: 1, Succs: []int{1}},
				{Start: 1, End: 2, Last: 1, Preds: []int{0}},
				{Start: 2, End: 3, Last: 2},
			},
			exit: -1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := cfg.New(instr.Marshal(tt.code), tt.handlers)

			require.NoError(t, err)
			require.Equal(t, tt.blocks, g.Blocks)
			require.Equal(t, tt.exit, g.Exit)
		})
	}

	failures := []struct {
		name string
		code []instr.Instruction
		err  *cfg.JumpError
	}{
		{name: "rejects a br past the code", code: []instr.Instruction{instr.MustNew(instr.BR, 10)}, err: &cfg.JumpError{Target: 13}},
		{name: "rejects a br_table past the code", code: []instr.Instruction{instr.MustNew(instr.BR_TABLE, 1, 0, 10)}, err: &cfg.JumpError{Target: 16}},
		{name: "rejects a resume clause past the code", code: []instr.Instruction{instr.MustNew(instr.RESUME, 1, 0, 1, 100), instr.MustNew(instr.RETURN)}, err: &cfg.JumpError{Target: 107}},
		{name: "rejects a br into an instruction", code: []instr.Instruction{instr.MustNew(instr.BR, 1), instr.MustNew(instr.I32_CONST, 1)}, err: &cfg.JumpError{Target: 4}},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			_, err := cfg.New(instr.Marshal(tt.code), nil)

			require.Equal(t, tt.err, err)
		})
	}
}

func TestJumpError_Error(t *testing.T) {
	require.EqualError(t, &cfg.JumpError{IP: 1, Target: 9}, "invalid jump: at=1 target=9")
}

func TestGraph_At(t *testing.T) {
	g, err := cfg.New(instr.Marshal([]instr.Instruction{instr.MustNew(instr.BR, 1), instr.MustNew(instr.NOP)}), nil)
	require.NoError(t, err)

	id, ok := g.At(3)
	require.True(t, ok)
	require.Equal(t, 1, id)

	id, ok = g.At(4)
	require.True(t, ok)
	require.Equal(t, g.Exit, id)

	_, ok = g.At(1)
	require.False(t, ok)
}

func TestGraph_Headers(t *testing.T) {
	t.Run("finds the offset a back edge targets", func(t *testing.T) {
		b := instr.NewBuilder()
		header, done := b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
		b.Bind(header)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 10).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(header)
		b.Bind(done).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)

		g, err := cfg.New(instr.Marshal(code), nil)

		require.NoError(t, err)
		require.Equal(t, []int{instr.MustNew(instr.I32_CONST, 0).Width() + instr.MustNew(instr.LOCAL_SET, 0).Width()}, g.Headers())
	})

	t.Run("finds none in straight-line code", func(t *testing.T) {
		g, err := cfg.New(instr.Marshal([]instr.Instruction{instr.MustNew(instr.RETURN)}), nil)

		require.NoError(t, err)
		require.Empty(t, g.Headers())
	})
}

func BenchmarkNew(b *testing.B) {
	b.Run("many_instructions", func(b *testing.B) {
		const n = 10000
		emit := make([]instr.Instruction, 0, n)
		for range n {
			emit = append(emit, instr.MustNew(instr.I32_CONST, 0))
		}
		code := instr.Marshal(emit)

		var err error
		b.ResetTimer()
		for b.Loop() {
			_, err = cfg.New(code, nil)
			if err != nil {
				break
			}
		}
		require.NoError(b, err)
	})
}
