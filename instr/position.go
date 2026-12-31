package instr

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Position maps the instructions from IP up to the next Position's IP (or the
// end of code) to the opaque source ID a front-end assigned; Source 0 is none.
type Position struct {
	IP     int
	Source uint32
}

// Find returns the Source of the Position covering ip, or 0 when none does.
// positions must be sorted by IP.
func Find(positions []Position, ip int) uint32 {
	i, found := slices.BinarySearchFunc(positions, ip, func(p Position, ip int) int {
		return p.IP - ip
	})
	if found {
		return positions[i].Source
	}
	if i == 0 {
		return 0
	}
	return positions[i-1].Source
}

// ParsePosition parses the "ip=N source=M" form Position.String writes.
func ParsePosition(s string) (Position, error) {
	v, err := parseFields(s, "ip", "source")
	if err != nil {
		return Position{}, err
	}
	if v[0] > math.MaxInt32 {
		return Position{}, fmt.Errorf("ip %d is out of range", v[0])
	}
	return Position{IP: int(v[0]), Source: uint32(v[1])}, nil
}

func (p Position) String() string {
	return fmt.Sprintf("ip=%d source=%d", p.IP, p.Source)
}

// parseFields reads the "key=N" fields of s, one for each key, and returns the
// 32-bit values in the order of keys.
func parseFields(s string, keys ...string) ([]uint64, error) {
	values := make([]uint64, len(keys))
	seen := make([]bool, len(keys))
	for _, f := range strings.Fields(s) {
		key, val, ok := strings.Cut(f, "=")
		if !ok {
			return nil, fmt.Errorf("invalid field %q (expected key=value)", f)
		}
		i := slices.Index(keys, key)
		if i < 0 || seen[i] {
			return nil, fmt.Errorf("unknown or repeated field %q", key)
		}
		v, err := strconv.ParseUint(val, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid value %q: %w", val, err)
		}
		values[i], seen[i] = v, true
	}
	if i := slices.Index(seen, false); i >= 0 {
		return nil, fmt.Errorf("%q needs %s", s, keys[i])
	}
	return values, nil
}
