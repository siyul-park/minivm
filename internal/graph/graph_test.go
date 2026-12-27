package graph_test

import (
	"testing"

	"github.com/siyul-park/minivm/internal/graph"
	"github.com/stretchr/testify/require"
)

type fixture struct {
	succ [][]int
	pred [][]int
}

func (g *fixture) Len() int         { return len(g.succ) }
func (g *fixture) Succ(n int) []int { return g.succ[n] }
func (g *fixture) Pred(n int) []int { return g.pred[n] }

func newFixture(n int, edges [][2]int) *fixture {
	g := &fixture{succ: make([][]int, n), pred: make([][]int, n)}
	for _, e := range edges {
		from, to := e[0], e[1]
		g.succ[from] = append(g.succ[from], to)
		g.pred[to] = append(g.pred[to], from)
	}
	return g
}

func TestEqual(t *testing.T) {
	branch := newFixture(3, [][2]int{{0, 1}, {0, 2}})
	for _, tt := range []struct {
		name  string
		other *fixture
		want  bool
	}{
		{name: "the same edges", other: newFixture(3, [][2]int{{0, 1}, {0, 2}}), want: true},
		{name: "a node more", other: newFixture(4, [][2]int{{0, 1}, {0, 2}})},
		{name: "an edge more", other: newFixture(3, [][2]int{{0, 1}, {0, 2}, {1, 2}})},
		{name: "another order of edges", other: newFixture(3, [][2]int{{0, 2}, {0, 1}})},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, graph.Equal(branch, tt.other))
		})
	}
}
