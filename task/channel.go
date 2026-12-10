package task

import (
	"slices"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// channel buffers values between tasks. It holds one reference to each value in
// buf, which Refs reports, and one to each parked sender's value, which it does
// not.
type channel struct {
	cap    int
	buf    []types.Boxed
	closed bool
	sendq  []sender
	recvq  []*task
}

// sender is a parked task and the value it sends.
type sender struct {
	task  *task
	value types.Boxed
}

var (
	// Channel returns a channel that buffers up to its capacity of values; a
	// negative capacity is interp.ErrIndexOutOfRange. It needs no scheduler.
	Channel = interp.NewHostFunction(&types.FunctionType{
		Params:  []types.Type{types.TypeI32()},
		Returns: []types.Type{types.TypeAny()},
	}, makeChannel)

	// Close closes a channel. It is idempotent. Receivers parked on it resume
	// with (null, false), senders raise Closed, and the values it buffers stay
	// to be received.
	Close = interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}}, closeChannel)
)

var (
	// Send suspends a task until a channel takes a value: a parked receiver, else
	// buffer room, else a receiver that arrives. A closed channel raises Closed.
	Send = &types.Tag{
		Name: "task.send",
		Type: &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny()}},
	}

	// Recv suspends a task until a channel gives a value: a buffered one, else a
	// parked sender's. It resumes with (value, true), or with (null, false) when
	// the channel is closed and empty.
	Recv = &types.Tag{
		Name: "task.recv",
		Type: &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeAny(), types.TypeI1()}},
	}
)

var _ types.Traceable = (*channel)(nil)

// Kind returns the value kind.
func (ch *channel) Kind() types.Kind {
	return types.KindRef
}

// Type returns the value type.
func (ch *channel) Type() types.Type {
	return types.TypeAny()
}

// String returns a diagnostic form.
func (ch *channel) String() string {
	return "task.channel"
}

// Refs reports the references to the buffered values.
func (ch *channel) Refs(dst []types.Ref) []types.Ref {
	for _, value := range ch.buf {
		if value.Kind() == types.KindRef {
			dst = append(dst, types.Ref(value.Ref()))
		}
	}
	return dst
}

// send serves Send for t: it takes the channel's reference and the value, and
// hands the value over without waiting when it can.
func send(s *sched, t *task, args []types.Boxed) (wake, bool) {
	ch := channelOf(s.vm.Heap(), args[0])
	switch {
	case ch == nil:
		s.vm.Heap().Release(args[0])
		s.vm.Heap().Release(args[1])
		return s.raise(t, interp.ErrTypeMismatch)
	case ch.closed:
		s.vm.Heap().Release(args[0])
		s.vm.Heap().Release(args[1])
		return s.raise(t, failure(Closed))
	case len(ch.recvq) > 0:
		r := ch.recvq[0]
		ch.recvq = ch.recvq[1:]
		s.unpark(r)
		s.ready = append(s.ready, wake{task: r, args: [2]types.Boxed{args[1], types.BoxI1(true)}, n: 2})
	case len(ch.buf) < ch.cap:
		ch.buf = append(ch.buf, args[1])
	case s.cancelled(t):
		s.vm.Heap().Release(args[0])
		s.vm.Heap().Release(args[1])
		return s.raise(t, failure(Cancelled))
	default:
		ch.sendq = append(ch.sendq, sender{task: t, value: args[1]})
		t.wait = wait{ch: ch, ref: args[0]}
		return wake{}, false
	}
	s.vm.Heap().Release(args[0])
	return wake{task: t}, true
}

// recv serves Recv for t: it takes the channel's reference and receives
// without waiting when it can.
func recv(s *sched, t *task, args []types.Boxed) (wake, bool) {
	ch := channelOf(s.vm.Heap(), args[0])
	var value types.Boxed
	switch {
	case ch == nil:
		s.vm.Heap().Release(args[0])
		return s.raise(t, interp.ErrTypeMismatch)
	case len(ch.buf) > 0:
		value = ch.buf[0]
		ch.buf = ch.buf[1:]
		if len(ch.sendq) > 0 {
			ch.buf = append(ch.buf, ch.pop(s))
		}
	case len(ch.sendq) > 0:
		value = ch.pop(s)
	case ch.closed:
		s.vm.Heap().Release(args[0])
		return wake{task: t, args: [2]types.Boxed{types.BoxedNull, types.BoxI1(false)}, n: 2}, true
	case s.cancelled(t):
		s.vm.Heap().Release(args[0])
		return s.raise(t, failure(Cancelled))
	default:
		ch.recvq = append(ch.recvq, t)
		t.wait = wait{ch: ch, ref: args[0]}
		return wake{}, false
	}
	s.vm.Heap().Release(args[0])
	return wake{task: t, args: [2]types.Boxed{value, types.BoxI1(true)}, n: 2}, true
}

func makeChannel(i *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
	if params[0].I32() < 0 {
		return 0, nil, interp.ErrIndexOutOfRange
	}
	addr, err := i.Alloc(&channel{cap: int(params[0].I32())})
	if err != nil {
		return 0, nil, err
	}
	results[0] = types.BoxRef(addr)
	return 1, nil, nil
}

func closeChannel(i *interp.Interpreter, params, _ []types.Boxed) (int, *types.Tag, error) {
	ch := channelOf(i.Heap(), params[0])
	if ch == nil {
		return 0, nil, interp.ErrTypeMismatch
	}
	if ch.closed {
		return 0, nil, nil
	}
	ch.closed = true
	if s := of(i); s != nil {
		ch.close(s)
	}
	return 0, nil, nil
}

// channelOf returns the channel that value refers to, or nil.
func channelOf(h *types.Heap, value types.Boxed) *channel {
	if value.Kind() != types.KindRef || !h.Alive(value.Ref()) {
		return nil
	}
	ch, _ := h.At(value.Ref()).(*channel)
	return ch
}

// close wakes every parked receiver with (null, false) and every parked sender
// with Closed.
func (ch *channel) close(s *sched) {
	recvq, sendq := ch.recvq, ch.sendq
	ch.recvq, ch.sendq = nil, nil
	for _, r := range recvq {
		s.unpark(r)
		s.ready = append(s.ready, wake{task: r, args: [2]types.Boxed{types.BoxedNull, types.BoxI1(false)}, n: 2})
	}
	for _, sd := range sendq {
		s.unpark(sd.task)
		s.vm.Heap().Release(sd.value)
		if w, ok := s.raise(sd.task, failure(Closed)); ok {
			s.ready = append(s.ready, w)
		}
	}
}

// pop takes the first parked sender's value and makes the sender ready.
func (ch *channel) pop(s *sched) types.Boxed {
	sd := ch.sendq[0]
	ch.sendq = ch.sendq[1:]
	s.unpark(sd.task)
	s.ready = append(s.ready, wake{task: sd.task})
	return sd.value
}

// remove takes the waiting task t out of the senders and receivers of ch and
// releases the value a sender held.
func (ch *channel) remove(s *sched, t *task) {
	if at := slices.IndexFunc(ch.sendq, func(sd sender) bool { return sd.task == t }); at >= 0 {
		s.vm.Heap().Release(ch.sendq[at].value)
		ch.sendq = slices.Delete(ch.sendq, at, at+1)
	}
	ch.recvq = slices.DeleteFunc(ch.recvq, func(r *task) bool { return r == t })
}
