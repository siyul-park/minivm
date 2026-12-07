package task_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/task"
	"github.com/siyul-park/minivm/types"
)

// channel emits a new channel of capacity n into global g.
func channel(b *instr.Builder, n int32, g uint64) {
	b.Emit(instr.I32_CONST, uint64(uint32(n))).Emit(instr.CONST_GET, cChannel).Emit(instr.CALL).Emit(instr.GLOBAL_SET, g)
}

// sendMark emits sends of each v on the channel in global g, recording 100+v after each.
func sendMark(b *instr.Builder, g uint64, values ...int32) {
	for _, v := range values {
		b.Emit(instr.GLOBAL_GET, g)
		boxed(b, v)
		b.Emit(instr.SUSPEND, tSend)
		mark(b, 100+v)
	}
}

// closeChannel emits a close of the channel in global g.
func closeChannel(b *instr.Builder, g uint64) {
	b.Emit(instr.GLOBAL_GET, g).Emit(instr.CONST_GET, cClose).Emit(instr.CALL)
}

// finish emits the return of 0.
func finish(b *instr.Builder) {
	b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
}

func TestChannel(t *testing.T) {
	t.Run("hands values over in order at a rendezvous", func(t *testing.T) {
		producer := fn(t, func(b *instr.Builder) {
			sendMark(b, 0, 1, 2, 3)
			finish(b)
		})
		consumer := fn(t, func(b *instr.Builder) {
			for range 3 {
				recvMark(b, 0)
			}
			finish(b)
		})
		root := fn(t, func(b *instr.Builder) {
			channel(b, 0, 0)
			spawn(b, cChild)
			b.Emit(instr.DROP)
			spawn(b, cChild+1)
			b.Emit(instr.DROP)
			finish(b)
		})

		_, marks, err := play(t, context.Background(), nil, root, producer, consumer)
		require.NoError(t, err)
		require.Equal(t, []int32{1, 101, 102, 2, 3, 103}, marks)
	})

	t.Run("rejects a negative capacity", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			channel(b, -1, 0)
			finish(b)
		})

		_, _, err := play(t, context.Background(), nil, root)
		require.Equal(t, interp.TrapCodeIndexOutOfRange, interp.ErrorCode(err))
	})

	t.Run("needs no scheduler to be created", func(t *testing.T) {
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(task.Channel))
		vm := interp.MustNew(prog)
		t.Cleanup(func() { require.NoError(t, vm.Close()) })

		require.NoError(t, vm.Run(context.Background()))
	})
}

func TestSend(t *testing.T) {
	t.Run("parks a sender until a receiver makes room", func(t *testing.T) {
		producer := fn(t, func(b *instr.Builder) {
			sendMark(b, 0, 1, 2)
			finish(b)
		})
		consumer := fn(t, func(b *instr.Builder) {
			sleep(b, 0)
			recvMark(b, 0)
			recvMark(b, 0)
			finish(b)
		})
		root := fn(t, func(b *instr.Builder) {
			channel(b, 1, 0)
			spawn(b, cChild)
			b.Emit(instr.DROP)
			spawn(b, cChild+1)
			b.Emit(instr.DROP)
			finish(b)
		})

		_, marks, err := play(t, context.Background(), nil, root, producer, consumer)
		require.NoError(t, err)
		require.Equal(t, []int32{101, 1, 2, 102}, marks, "the second send waited for the first receive")
	})

	t.Run("raises Closed on a closed channel", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			channel(b, 1, 0)
			closeChannel(b, 0)
			catchCode(b, func() { sendMark(b, 0, 1) })
			finish(b)
		})

		_, marks, err := play(t, context.Background(), nil, root)
		require.NoError(t, err)
		require.Equal(t, []int32{int32(task.Closed)}, marks)
	})

	t.Run("releases the value of a cancelled sender", func(t *testing.T) {
		sender := fn(t, func(b *instr.Builder) {
			b.Emit(instr.GLOBAL_GET, 0)
			spawn(b, cChild+1)
			b.Emit(instr.SUSPEND, tSend)
			finish(b)
		})
		root := fn(t, func(b *instr.Builder) {
			loop, done := b.Label(), b.Label()
			b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 10000).Emit(instr.I32_GE_S).BrIf(done)
			channel(b, 0, 0)
			spawn(b, cChild)
			b.Emit(instr.GLOBAL_SET, 1)
			sleep(b, 0)
			b.Emit(instr.GLOBAL_GET, 1).Emit(instr.CONST_GET, cCancel).Emit(instr.CALL)
			sleep(b, 0)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done)
			finish(b)
		}, types.TypeI32())
		quick := fn(t, func(b *instr.Builder) { finish(b) })

		_, _, err := play(t, context.Background(), []interp.Option{interp.WithHeapLimit(256)}, root, sender, quick)
		require.NoError(t, err)
	})
}

func TestRecv(t *testing.T) {
	t.Run("drains the buffer of a closed channel, then returns null and false", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			channel(b, 1, 0)
			sendMark(b, 0, 5)
			closeChannel(b, 0)
			recvMark(b, 0)
			recvMark(b, 0)
			finish(b)
		})

		_, marks, err := play(t, context.Background(), nil, root)
		require.NoError(t, err)
		require.Equal(t, []int32{105, 5, -1}, marks)
	})

	t.Run("reports a deadlock when no sender can come", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			channel(b, 0, 0)
			recvMark(b, 0)
			finish(b)
		})

		_, _, err := play(t, context.Background(), nil, root)
		require.ErrorIs(t, err, task.ErrDeadlock)
	})
}

func TestClose(t *testing.T) {
	t.Run("wakes a receiver with null and a sender with Closed, and is idempotent", func(t *testing.T) {
		receiver := fn(t, func(b *instr.Builder) {
			recvMark(b, 0)
			finish(b)
		})
		sender := fn(t, func(b *instr.Builder) {
			catchCode(b, func() { sendMark(b, 1, 1) })
			finish(b)
		})
		root := fn(t, func(b *instr.Builder) {
			channel(b, 0, 0)
			channel(b, 0, 1)
			spawn(b, cChild)
			b.Emit(instr.DROP)
			spawn(b, cChild+1)
			b.Emit(instr.DROP)
			sleep(b, 0)
			closeChannel(b, 0)
			closeChannel(b, 1)
			closeChannel(b, 0)
			finish(b)
		})

		_, marks, err := play(t, context.Background(), nil, root, receiver, sender)
		require.NoError(t, err)
		require.Equal(t, []int32{-1, int32(task.Closed)}, marks)
	})
}
