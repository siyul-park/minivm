package pass_test

import (
	"errors"
	"testing"

	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/program"
	"github.com/stretchr/testify/require"
)

func TestNewPipeline(t *testing.T) {
	require.NotNil(t, pass.NewPipeline[*program.Program]())
}

func TestPipeline_Add(t *testing.T) {
	var log []string
	add := func(name string) pass.Pass[*program.Program] {
		return runner[*program.Program, pass.Preserved](func(*pass.AnalysisManager, *program.Program) (pass.Preserved, error) {
			log = append(log, name)
			return pass.All, nil
		})
	}
	pipeline := pass.NewPipeline[*program.Program]()
	pipeline.Add(add("a"), add("b"))
	pipeline.Add(add("c"))

	_, err := pipeline.Run(pass.NewAnalysisManager(), program.New(nil))

	require.NoError(t, err)
	require.Equal(t, []string{"a", "b", "c"}, log)
}

func TestPipeline_Run(t *testing.T) {
	for _, tt := range []struct {
		name      string
		reports   []pass.Preserved
		err       error
		preserved pass.Preserved
		runs      int
	}{
		{name: "reports all when it has no pass", preserved: pass.All},
		{name: "reports what every pass preserved", reports: []pass.Preserved{pass.All, pass.CFG, pass.All}, preserved: pass.CFG, runs: 3},
		{name: "stops at an error and reports none", reports: []pass.Preserved{pass.All, pass.All}, err: errors.New("fail"), preserved: pass.None, runs: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			runs, computed := 0, 0
			size := &pass.Analysis[int, int]{Run: func(*pass.AnalysisManager, int) int { computed++; return 0 }}
			m := pass.NewAnalysisManager()
			size.Get(m, 1)
			pipeline := pass.NewPipeline[int]()
			for _, preserved := range tt.reports {
				pipeline.Add(runner[int, pass.Preserved](func(*pass.AnalysisManager, int) (pass.Preserved, error) { runs++; return preserved, tt.err }))
			}

			preserved, err := pipeline.Run(m, 1)

			require.Equal(t, tt.err, err)
			require.Equal(t, tt.preserved, preserved)
			require.Equal(t, tt.runs, runs)
			size.Get(m, 1)
			require.Equal(t, preserved == pass.All, computed == 1)
		})
	}
}
