package fixtures

import (
	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/siyul-park/minivm/types"
)

type richardsKernel struct {
	head, current *richardsTask
	tasks         [6]*richardsTask
	holds, queued int
}

type richardsTask struct {
	link             *richardsTask
	ident, priority  int
	queue            *richardsPacket
	run              int
	pending, waiting bool
	held             bool
	control, count   int
	work, device     *richardsPacket
}

type richardsPacket struct {
	link             *richardsPacket
	ident, kind, arg int
	data             []int
}

const (
	richardsIdle = iota
	richardsWorker
	richardsHandlerA
	richardsHandlerB
	richardsDeviceA
	richardsDeviceB
)

const (
	richardsDevicePacket = iota
	richardsWorkPacket
)

func init() {
	run := func() int32 { return richards(200) }
	registry.Register(registry.Spec{
		Name:   "richards",
		Result: func() types.Value { return types.I32(run()) },
		Native: registry.Native{I32: run},
	})
}

// richards is the operating system simulation of Octane and Are We Fast Yet
// (M. Richards), with a shorter idle count.
func richards(count int) int32 {
	k := &richardsKernel{}
	k.spawn(richardsIdle, 0, nil, richardsIdle, false, 1, count)
	q := richardsPackets(2, richardsWorker, richardsWorkPacket)
	k.spawn(richardsWorker, 1000, q, richardsWorker, true, richardsHandlerA, 0)
	q = richardsPackets(3, richardsDeviceA, richardsDevicePacket)
	k.spawn(richardsHandlerA, 2000, q, richardsHandlerA, true, 0, 0)
	q = richardsPackets(3, richardsDeviceB, richardsDevicePacket)
	k.spawn(richardsHandlerB, 3000, q, richardsHandlerA, true, 0, 0)
	k.spawn(richardsDeviceA, 4000, nil, richardsDeviceA, true, 0, 0)
	k.spawn(richardsDeviceB, 5000, nil, richardsDeviceA, true, 0, 0)
	k.schedule()
	return int32(k.queued*1000 + k.holds)
}

func richardsPackets(n, ident, kind int) *richardsPacket {
	var q *richardsPacket
	for i := 0; i < n; i++ {
		q = &richardsPacket{link: q, ident: ident, kind: kind, data: make([]int, 4)}
	}
	return q
}

// spawn adds a task; run selects its behaviour by the identifier of the first
// task that has it.
func (k *richardsKernel) spawn(ident, priority int, queue *richardsPacket, run int, waiting bool, control, count int) {
	t := &richardsTask{
		link: k.head, ident: ident, priority: priority, queue: queue, run: run,
		pending: queue != nil, waiting: waiting, control: control, count: count,
	}
	k.head = t
	k.tasks[ident] = t
}

func (k *richardsKernel) schedule() {
	t := k.head
	for t != nil {
		k.current = t
		if t.held || !t.pending && t.waiting {
			t = t.link
		} else {
			t = k.step(t)
		}
	}
}

func (k *richardsKernel) step(t *richardsTask) *richardsTask {
	var p *richardsPacket
	if t.pending && t.waiting {
		p = t.queue
		t.queue = p.link
		t.waiting = false
		t.pending = t.queue != nil
	}
	switch t.run {
	case richardsIdle:
		return k.idle(t)
	case richardsWorker:
		return k.work(t, p)
	case richardsHandlerA:
		return k.handle(t, p)
	}
	return k.drive(t, p)
}

func (k *richardsKernel) idle(t *richardsTask) *richardsTask {
	t.count--
	if t.count == 0 {
		return k.hold()
	}
	if t.control&1 == 0 {
		t.control >>= 1
		return k.release(richardsDeviceA)
	}
	t.control = t.control>>1 ^ 0xD008
	return k.release(richardsDeviceB)
}

func (k *richardsKernel) work(t *richardsTask, p *richardsPacket) *richardsTask {
	if p == nil {
		return k.wait()
	}
	if t.control == richardsHandlerA {
		t.control = richardsHandlerB
	} else {
		t.control = richardsHandlerA
	}
	p.ident = t.control
	p.arg = 0
	for i := 0; i < len(p.data); i++ {
		t.count++
		if t.count > 26 {
			t.count = 1
		}
		p.data[i] = 64 + t.count
	}
	return k.enqueue(p)
}

func (k *richardsKernel) handle(t *richardsTask, p *richardsPacket) *richardsTask {
	if p != nil {
		if p.kind == richardsWorkPacket {
			t.work = richardsAppend(p, t.work)
		} else {
			t.device = richardsAppend(p, t.device)
		}
	}
	if w := t.work; w != nil {
		if w.arg >= len(w.data) {
			t.work = w.link
			return k.enqueue(w)
		}
		if v := t.device; v != nil {
			t.device = v.link
			v.arg = w.data[w.arg]
			w.arg++
			return k.enqueue(v)
		}
	}
	return k.wait()
}

func (k *richardsKernel) drive(t *richardsTask, p *richardsPacket) *richardsTask {
	if p != nil {
		t.work = p
		return k.hold()
	}
	if t.work == nil {
		return k.wait()
	}
	v := t.work
	t.work = nil
	return k.enqueue(v)
}

func (k *richardsKernel) enqueue(p *richardsPacket) *richardsTask {
	t := k.tasks[p.ident]
	if t == nil {
		return nil
	}
	k.queued++
	p.link = nil
	p.ident = k.current.ident
	if t.queue != nil {
		t.queue = richardsAppend(p, t.queue)
		return k.current
	}
	t.queue = p
	t.pending = true
	if t.priority > k.current.priority {
		return t
	}
	return k.current
}

func (k *richardsKernel) wait() *richardsTask {
	k.current.waiting = true
	return k.current
}

func (k *richardsKernel) hold() *richardsTask {
	k.holds++
	k.current.held = true
	return k.current.link
}

func (k *richardsKernel) release(ident int) *richardsTask {
	t := k.tasks[ident]
	if t == nil {
		return nil
	}
	t.held = false
	if t.priority > k.current.priority {
		return t
	}
	return k.current
}

// richardsAppend puts p at the end of q and returns the head.
func richardsAppend(p, q *richardsPacket) *richardsPacket {
	p.link = nil
	if q == nil {
		return p
	}
	n := q
	for n.link != nil {
		n = n.link
	}
	n.link = p
	return q
}
