package jit_test

import (
	"slices"
	"strconv"
	"sync"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
)

// resumes is a copy of the resume table of s, a cache of size addresses,
// read where native code reads it (Cache.Resumes).
func resumes(s *jit.Cache, size int) []uintptr {
	return slices.Clone(unsafe.Slice((*uintptr)(s.Resumes()), 2*jit.Rewinds*size))
}

func TestNewCache(t *testing.T) {
	t.Run("serves the given number of addresses", func(t *testing.T) {
		s := jit.NewCache(4)
		require.Nil(t, s.Code(3))
		require.NoError(t, s.Close())
	})

	t.Run("rejects a non-positive size", func(t *testing.T) {
		require.Panics(t, func() { jit.NewCache(0) })
	})
}

func TestCache_Resumes(t *testing.T) {
	s := jit.NewCache(2)
	t.Cleanup(func() { require.NoError(t, s.Close()) })

	first := s.Resumes()
	require.Equal(t, first, s.Resumes())
	require.Equal(t, make([]uintptr, 2*2*jit.Rewinds), resumes(s, 2))
}

func TestCache_Natives(t *testing.T) {
	s := jit.NewCache(2)
	t.Cleanup(func() { require.NoError(t, s.Close()) })

	require.NotNil(t, s.Natives())
	first := s.Natives()
	require.Equal(t, first, s.Natives())
}

func TestCache_Code(t *testing.T) {
	s := jit.NewCache(2)
	t.Cleanup(func() { require.NoError(t, s.Close()) })

	require.Nil(t, s.Code(0))
	c := code(t, 0, jit.Baseline)
	require.True(t, s.Publish(c))
	require.Equal(t, c, s.Code(0))
	require.Nil(t, s.Code(-1))
	require.Nil(t, s.Code(2))
}

func TestCache_CodeAt(t *testing.T) {
	s := jit.NewCache(2)
	t.Cleanup(func() { require.NoError(t, s.Close()) })

	require.Nil(t, s.CodeAt(1, 12))
	c := osrCode(t, 1, 12, jit.Optimized)
	require.True(t, s.Publish(c))
	require.Equal(t, c, s.CodeAt(1, 12))
	// An OSR code is never a call target: it never reaches the ordinary
	// per-address publish path Code reads.
	require.Nil(t, s.Code(1))
}

func TestCache_Find(t *testing.T) {
	s := jit.NewCache(1)
	t.Cleanup(func() { require.NoError(t, s.Close()) })

	c := code(t, 0, jit.Baseline)
	require.True(t, s.Publish(c))

	require.Equal(t, c, s.Find(c.Entry()))
	require.Equal(t, c, s.Find(c.Entry()+3))
	require.Nil(t, s.Find(c.Entry()+4))
	require.Nil(t, s.Find(c.Entry()-1))

	o := osrCode(t, 0, 12, jit.Optimized)
	require.True(t, s.Publish(o))
	require.Equal(t, o, s.Find(o.Entry()))
}

func TestCache_Publish(t *testing.T) {
	t.Run("installs at its address and a higher tier replaces it", func(t *testing.T) {
		s := jit.NewCache(2)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		low := code(t, 1, jit.Baseline)
		require.True(t, s.Publish(low))
		require.Equal(t, low, s.Code(1))

		high := code(t, 1, jit.Optimized)
		require.True(t, s.Publish(high))
		require.Equal(t, high, s.Code(1))
		require.Equal(t, low, s.Find(low.Entry()))
	})

	t.Run("refuses and frees a tier no higher than the published one", func(t *testing.T) {
		s := jit.NewCache(2)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		first := code(t, 0, jit.Optimized)
		require.True(t, s.Publish(first))

		stale := code(t, 0, jit.Optimized)
		require.False(t, s.Publish(stale))
		require.Equal(t, first, s.Code(0))
		require.NoError(t, stale.Free())
	})

	t.Run("enters a code's rewind entries as its address's resume pairs, while a pair is free or of the same ip", func(t *testing.T) {
		s := jit.NewCache(2)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		var entries []jit.Entry
		for j := range jit.Rewinds + 1 {
			entries = append(entries, jit.Entry{IP: 12 + j, Offset: 4 * j})
		}
		low := code(t, 1, jit.Baseline, entries[:2]...)
		require.True(t, s.Publish(low))
		require.Equal(t, slices.Concat(make([]uintptr, 2*jit.Rewinds), []uintptr{12, low.Native(), 13, low.Native() + 4}, make([]uintptr, 2*jit.Rewinds-4)), resumes(s, 2))

		high := code(t, 1, jit.Optimized, entries[1:]...)
		require.True(t, s.Publish(high))
		want := []uintptr{12, 0}
		for j := 1; j < jit.Rewinds; j++ {
			want = append(want, uintptr(12+j), high.Native()+uintptr(4*j))
		}
		require.Equal(t, slices.Concat(make([]uintptr, 2*jit.Rewinds), want), resumes(s, 2))
	})

	t.Run("keys a RESUME's rewind entry by its ip and its body's callee", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		if strconv.IntSize < 64 {
			t.Skip("a rewind key packs the callee into the high half of a 64-bit word")
		}
		callee := uint64(3)
		c := code(t, 0, jit.Optimized, jit.Entry{IP: 12, Offset: 4, Callee: int(callee)}, jit.Entry{IP: 12, Offset: 8})
		require.True(t, s.Publish(c))
		require.Equal(t, []uintptr{uintptr(12 | callee<<32), c.Native() + 4, 12, c.Native() + 8}, resumes(s, 1)[:4])
	})

	t.Run("marks a call's resume pair with its ownership and keeps the pair when a recompile changes it", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		if strconv.IntSize < 64 {
			t.Skip("a rewind key packs the ownership into the high half of a 64-bit word")
		}
		owning := code(t, 0, jit.Baseline, jit.Entry{IP: 12, Offset: 4, Owned: true})
		require.True(t, s.Publish(owning))
		require.Equal(t, []uintptr{uintptr(uint64(12) | 1<<63), owning.Native() + 4}, resumes(s, 1)[:2])

		lending := code(t, 0, jit.Optimized, jit.Entry{IP: 12, Offset: 8})
		require.True(t, s.Publish(lending))
		require.Equal(t, []uintptr{12, lending.Native() + 8, 0, 0}, resumes(s, 1)[:4])
	})

	t.Run("enters no rewind entry of an OSR code", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c, err := jit.NewCode(arm64.New(), 0, 12, true, jit.Optimized, jit.Assembly{Bytes: ret(), Entries: []jit.Entry{{IP: 12}}})
		require.NoError(t, err)
		require.True(t, s.Publish(c))
		require.Equal(t, make([]uintptr, 2*jit.Rewinds), resumes(s, 1))
	})

	t.Run("refuses a zero tier even when nothing is published", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := code(t, 0, 0)
		require.False(t, s.Publish(c))
		require.Nil(t, s.Code(0))
	})

	t.Run("refuses an out-of-range address", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := code(t, 1, jit.Baseline)
		require.False(t, s.Publish(c))
		require.NoError(t, c.Free())
	})

	t.Run("installs an OSR code per (address, IP), leaving natives untouched", func(t *testing.T) {
		s := jit.NewCache(2)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := osrCode(t, 1, 12, jit.Optimized)
		require.True(t, s.Publish(c))
		require.Equal(t, c, s.CodeAt(1, 12))
		require.Nil(t, s.Code(1))
	})

	t.Run("refuses a second OSR publish at the same (address, IP)", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		first := osrCode(t, 0, 12, jit.Optimized)
		require.True(t, s.Publish(first))

		second := osrCode(t, 0, 12, jit.Optimized)
		require.False(t, s.Publish(second))
		require.Equal(t, first, s.CodeAt(0, 12))
		require.NoError(t, second.Free())
	})

	t.Run("distinguishes two OSR headers of the same function", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		a := osrCode(t, 0, 12, jit.Optimized)
		b := osrCode(t, 0, 40, jit.Optimized)
		require.True(t, s.Publish(a))
		require.True(t, s.Publish(b))
		require.Equal(t, a, s.CodeAt(0, 12))
		require.Equal(t, b, s.CodeAt(0, 40))
	})

	t.Run("installs an OSR code whose header sits at IP 0 as OSR, not as ordinary entry code", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := osrCode(t, 0, 0, jit.Baseline)
		require.True(t, s.Publish(c))
		require.Equal(t, c, s.CodeAt(0, 0))
		require.Nil(t, s.Code(0))
	})

	t.Run("publishes, invalidates, and reclaims safely from concurrent goroutines", func(t *testing.T) {
		s := jit.NewCache(4)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		var wg sync.WaitGroup
		for addr := range 4 {
			for _, tier := range []jit.Tier{jit.Baseline, jit.Optimized} {
				c := code(t, addr, tier)
				wg.Add(1)
				go func(c *jit.Code) {
					defer wg.Done()
					s.Publish(c)
				}(c)
			}
			osr := osrCode(t, addr, 12, jit.Optimized)
			wg.Add(1)
			go func(c *jit.Code) {
				defer wg.Done()
				s.Publish(c)
				_ = s.CodeAt(addr, 12)
				s.InvalidateAt(addr, 12)
			}(osr)
		}
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r := s.Attach()
				s.Find(0)
				r.Quiesce()
				_ = s.Reclaim()
				r.Detach()
			}()
		}
		wg.Wait()
	})
}

func TestCache_Invalidate(t *testing.T) {
	t.Run("clears the published code and keeps it findable while invalidated", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := code(t, 0, jit.Optimized)
		require.True(t, s.Publish(c))

		s.Invalidate(0)
		require.Nil(t, s.Code(0))
		require.Equal(t, c, s.Find(c.Entry()))

		// Nothing is published at 0 anymore, so even a lower tier installs.
		low := code(t, 0, jit.Baseline)
		require.True(t, s.Publish(low))
	})

	t.Run("clears its rewind entries and keeps their pairs' ips for its next code", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		require.True(t, s.Publish(code(t, 0, jit.Optimized, jit.Entry{IP: 12, Offset: 4})))
		s.Invalidate(0)
		require.Equal(t, []uintptr{12, 0}, resumes(s, 1)[:2])

		c := code(t, 0, jit.Baseline, jit.Entry{IP: 12, Offset: 8})
		require.True(t, s.Publish(c))
		require.Equal(t, []uintptr{12, c.Native() + 8}, resumes(s, 1)[:2])
	})

	t.Run("is a no-op when nothing is published", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		s.Invalidate(0)
		require.Nil(t, s.Code(0))
	})

	t.Run("is a no-op out of range", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		require.NotPanics(t, func() {
			s.Invalidate(-1)
			s.Invalidate(1)
		})
	})
}

func TestCache_InvalidateAt(t *testing.T) {
	t.Run("clears the published OSR code and keeps it findable while invalidated", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := osrCode(t, 0, 12, jit.Optimized)
		require.True(t, s.Publish(c))

		s.InvalidateAt(0, 12)
		require.Nil(t, s.CodeAt(0, 12))
		require.Equal(t, c, s.Find(c.Entry()))
	})

	t.Run("is a no-op when nothing is published there", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		s.InvalidateAt(0, 12)
		require.Nil(t, s.CodeAt(0, 12))
	})
}

func TestCache_Attach(t *testing.T) {
	s := jit.NewCache(1)
	t.Cleanup(func() { require.NoError(t, s.Close()) })

	c := code(t, 0, jit.Baseline)
	require.True(t, s.Publish(c))
	s.Invalidate(0)

	// A reader attached after the invalidation never saw c.
	s.Attach()
	require.NoError(t, s.Reclaim())
	require.Nil(t, s.Find(c.Entry()))
}

func TestCache_Reclaim(t *testing.T) {
	t.Run("frees every invalidated code when no reader is attached", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := code(t, 0, jit.Baseline)
		require.True(t, s.Publish(c))
		s.Invalidate(0)
		o := osrCode(t, 0, 12, jit.Optimized)
		require.True(t, s.Publish(o))
		s.InvalidateAt(0, 12)

		require.NoError(t, s.Reclaim())
		require.Nil(t, s.Find(c.Entry()))
		require.Nil(t, s.Find(o.Entry()))
	})

	t.Run("keeps an invalidated code until every attached reader quiesces after its invalidation", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		a, b := s.Attach(), s.Attach()

		c := code(t, 0, jit.Baseline)
		require.True(t, s.Publish(c))
		s.Invalidate(0)

		require.NoError(t, s.Reclaim())
		require.Equal(t, c, s.Find(c.Entry()))

		a.Quiesce()
		require.NoError(t, s.Reclaim())
		require.Equal(t, c, s.Find(c.Entry()))

		b.Quiesce()
		require.NoError(t, s.Reclaim())
		require.Nil(t, s.Find(c.Entry()))
	})
}

func TestCache_Close(t *testing.T) {
	s := jit.NewCache(2)
	base := code(t, 0, jit.Baseline)
	require.True(t, s.Publish(base))
	opt := code(t, 0, jit.Optimized)
	require.True(t, s.Publish(opt))
	osr := osrCode(t, 1, 12, jit.Optimized)
	require.True(t, s.Publish(osr))

	require.NoError(t, s.Close())
}

func TestReader_Find(t *testing.T) {
	t.Run("finds the code holding pc, whichever it found last", func(t *testing.T) {
		s := jit.NewCache(2)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		r := s.Attach()
		a, b := code(t, 0, jit.Baseline), osrCode(t, 1, 12, jit.Optimized)
		require.True(t, s.Publish(a))
		require.True(t, s.Publish(b))

		require.Equal(t, a, r.Find(a.Entry()))
		require.Equal(t, a, r.Find(a.Entry()+3))
		require.Equal(t, b, r.Find(b.Entry()))
		require.Equal(t, a, r.Find(a.Entry()))
		require.Nil(t, r.Find(a.Entry()+4))
	})

	t.Run("forgets the code it found at a quiescent point", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		r := s.Attach()
		c := code(t, 0, jit.Baseline)
		require.True(t, s.Publish(c))
		require.Equal(t, c, r.Find(c.Entry()))

		s.Invalidate(0)
		require.NoError(t, s.Reclaim())
		require.Equal(t, c, r.Find(c.Entry()))

		r.Quiesce()
		require.NoError(t, s.Reclaim())
		require.Nil(t, r.Find(c.Entry()))
	})
}

func TestReader_Quiesce(t *testing.T) {
	s := jit.NewCache(2)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	r := s.Attach()

	before := code(t, 0, jit.Baseline)
	require.True(t, s.Publish(before))
	s.Invalidate(0)
	r.Quiesce()

	// Invalidated after r's quiescent point: r may still run it.
	after := code(t, 1, jit.Baseline)
	require.True(t, s.Publish(after))
	s.Invalidate(1)

	require.NoError(t, s.Reclaim())
	require.Nil(t, s.Find(before.Entry()))
	require.Equal(t, after, s.Find(after.Entry()))
}

func TestReader_Detach(t *testing.T) {
	s := jit.NewCache(1)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	r := s.Attach()

	c := code(t, 0, jit.Baseline)
	require.True(t, s.Publish(c))
	s.Invalidate(0)

	r.Detach()
	require.NoError(t, s.Reclaim())
	require.Nil(t, s.Find(c.Entry()))
}

// code returns a fresh, unpublished, non-OSR Code at address of tier with
// rewind entries: RETs up to the last entry's offset.
func code(t *testing.T, address int, tier jit.Tier, entries ...jit.Entry) *jit.Code {
	t.Helper()
	n := 1
	for _, e := range entries {
		n = max(n, e.Offset/len(ret())+1)
	}
	c, err := jit.NewCode(arm64.New(), address, 0, false, tier, jit.Assembly{Bytes: slices.Repeat(ret(), n), Entries: entries})
	require.NoError(t, err)
	return c
}

// osrCode returns a fresh, unpublished OSR Code at address rooted at ip.
func osrCode(t *testing.T, address, ip int, tier jit.Tier) *jit.Code {
	t.Helper()
	c, err := jit.NewCode(arm64.New(), address, ip, true, tier, jit.Assembly{Bytes: ret()})
	require.NoError(t, err)
	return c
}
