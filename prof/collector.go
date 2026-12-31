package prof

import (
	"slices"
	"strconv"

	"github.com/siyul-park/minivm/instr"
)

// Collector records execution samples and named metrics.
type Collector struct {
	total   uint64
	funcs   []samples
	ops     [256]uint64
	metrics []Metric
}

// Metric is one named measurement exported by a Collector. It is a plain value
// that crosses the package boundary; consumers read it without locking.
type Metric struct {
	Name   string
	Labels []Label
	Value  float64
}

// Label is one name/value pair attached to a Metric. Labels are kept in a
// deterministic order by the collector that emits them so metric output is
// stable across runs.
type Label struct {
	Key   string
	Value string
}

type samples struct {
	count uint64
	ips   []uint64
}

// NewCollector returns an empty collector.
func NewCollector() *Collector {
	return &Collector{}
}

// Metric returns the metric matching name and labels and whether it exists.
func (c *Collector) Metric(name string, labels ...Label) (float64, bool) {
	for _, m := range c.Metrics() {
		if m.Name == name && slices.Equal(m.Labels, labels) {
			return m.Value, true
		}
	}
	return 0, false
}

// Metrics returns the sample counters followed by the metrics added with AddMetric.
func (c *Collector) Metrics() []Metric {
	out := []Metric{{Name: "vm_samples_total", Value: float64(c.total)}}
	for fn := range c.funcs {
		fd := c.funcs[fn]
		if fd.count == 0 {
			continue
		}
		fnLabel := Label{Key: "func", Value: strconv.Itoa(fn)}
		out = append(out, Metric{
			Name:   "vm_func_samples_total",
			Labels: []Label{fnLabel},
			Value:  float64(fd.count),
		})
		for offset, n := range fd.ips {
			if n == 0 {
				continue
			}
			out = append(out, Metric{
				Name:   "vm_func_ip_samples_total",
				Labels: []Label{fnLabel, {Key: "ip", Value: strconv.Itoa(offset)}},
				Value:  float64(n),
			})
		}
	}
	for code, n := range c.ops {
		if n == 0 {
			continue
		}
		out = append(out, Metric{
			Name:   "vm_opcode_samples_total",
			Labels: []Label{{Key: "opcode", Value: opcodeLabel(instr.Opcode(code))}},
			Value:  float64(n),
		})
	}
	for _, metric := range c.metrics {
		metric.Labels = append([]Label(nil), metric.Labels...)
		out = append(out, metric)
	}
	return out
}

// Add records one execution sample at (fn, ip) for op.
func (c *Collector) Add(fn, ip int, op instr.Opcode) {
	if fn < 0 || ip < 0 {
		return
	}
	c.grow(fn, ip)
	c.total++
	c.funcs[fn].count++
	c.funcs[fn].ips[ip]++
	c.ops[op]++
}

// AddMetric adds value to the metric matching name and labels, creating it when absent.
func (c *Collector) AddMetric(name string, value float64, labels ...Label) {
	for i := range c.metrics {
		if c.metrics[i].Name == name && slices.Equal(c.metrics[i].Labels, labels) {
			c.metrics[i].Value += value
			return
		}
	}
	c.metrics = append(c.metrics, Metric{
		Name:   name,
		Labels: append([]Label(nil), labels...),
		Value:  value,
	})
}

// Total returns the number of recorded samples.
func (c *Collector) Total() uint64 {
	return c.total
}

// Samples returns the number of samples recorded in function fn.
func (c *Collector) Samples(fn int) uint64 {
	if fn < 0 || fn >= len(c.funcs) {
		return 0
	}
	return c.funcs[fn].count
}

// Functions returns the functions that have samples, in index order.
func (c *Collector) Functions() []int {
	var fns []int
	for fn, s := range c.funcs {
		if s.count > 0 {
			fns = append(fns, fn)
		}
	}
	return fns
}

// IPs returns the instruction pointers of fn that have samples.
func (c *Collector) IPs(fn int) []int {
	if fn < 0 || fn >= len(c.funcs) {
		return nil
	}
	var ips []int
	for offset, n := range c.funcs[fn].ips {
		if n > 0 {
			ips = append(ips, offset)
		}
	}
	return ips
}

// IP returns the number of samples at instruction pointer ip of fn.
func (c *Collector) IP(fn, ip int) uint64 {
	if fn < 0 || fn >= len(c.funcs) || ip < 0 || ip >= len(c.funcs[fn].ips) {
		return 0
	}
	return c.funcs[fn].ips[ip]
}

// Opcode returns the number of samples whose instruction has opcode op.
func (c *Collector) Opcode(op instr.Opcode) uint64 {
	return c.ops[op]
}

func (c *Collector) merge(o *Collector) {
	for fn := range o.funcs {
		fd := o.funcs[fn]
		if fd.count == 0 {
			continue
		}
		c.grow(fn, len(fd.ips)-1)
		c.total += fd.count
		c.funcs[fn].count += fd.count
		for offset, n := range fd.ips {
			if n == 0 {
				continue
			}
			c.funcs[fn].ips[offset] += n
		}
	}
	for code, n := range o.ops {
		c.ops[code] += n
	}
	for _, m := range o.metrics {
		c.AddMetric(m.Name, m.Value, m.Labels...)
	}
}

// grow ensures index fn and index ip within c.funcs[fn].ips are addressable,
// with amortized growth of each slice's capacity while sizing its length to
// exactly what's needed, so callers never scan padded trailing zeros.
func (c *Collector) grow(fn, ip int) {
	c.funcs = extend(c.funcs, fn+1)
	c.funcs[fn].ips = extend(c.funcs[fn].ips, ip+1)
}

// reset clears every recorded sample while keeping the backing arrays c.funcs
// and each function's ips grew to. A Pool flushes (and so resets) its local
// collector on every Put, so nil-ing these out here would defeat the
// geometric growth in grow and force a fresh allocation on the next borrow.
func (c *Collector) reset() {
	c.total = 0
	for i := range c.funcs {
		c.funcs[i].count = 0
		clear(c.funcs[i].ips)
	}
	clear(c.ops[:])
	clear(c.metrics)
	c.metrics = c.metrics[:0]
}

func extend[S ~[]E, E any](s S, need int) S {
	if len(s) >= need {
		return s
	}
	return append(s, make(S, need-len(s))...)
}

func opcodeLabel(op instr.Opcode) string {
	if typ := instr.TypeOf(op); typ.Mnemonic != "" {
		return typ.Mnemonic
	}
	return "0x" + strconv.FormatInt(int64(op), 16)
}
