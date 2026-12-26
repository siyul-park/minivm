package ssa_test

import (
	"testing"

	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
	"github.com/stretchr/testify/require"
)

func TestDefinitions(t *testing.T) {
	b := ssa.New("f")
	entry := b.Block()
	next := b.Block()
	param := b.Param(entry, ssa.TypeI32)
	sum := b.Value(ssa.TypeI32)
	b.Add(entry, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{param, param}, Results: []ssa.Value{sum}})
	b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: next, Args: []ssa.Value{sum}}}})
	joined := b.Param(next, ssa.TypeI32)
	b.Term(next, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{joined}})

	got := ssa.Definitions.Get(pass.NewAnalysisManager(), b.Build())

	require.Equal(t, ssa.Definition{Block: entry, Index: ^0}, got[param])
	require.Equal(t, ssa.Definition{Block: entry, Index: 0}, got[sum])
	require.Equal(t, ssa.Definition{Block: next, Index: ^0}, got[joined])
	require.Equal(t, ssa.Definition{Block: -1, Index: -1}, got[ssa.NoValue])
}

func TestIncoming(t *testing.T) {
	b := ssa.New("f")
	entry := b.Block()
	dead := b.Block()
	join := b.Block()
	b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: join}}})
	b.Term(dead, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: join}}})
	b.Term(join, ssa.Terminator{Term: ssa.TermReturn})

	got := ssa.Incoming.Get(pass.NewAnalysisManager(), b.Build())

	require.Equal(t, [][]ssa.Edge{nil, nil, {{Block: join}, {Block: join}}}, got)
}
