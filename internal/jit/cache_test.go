package jit_test

import (
	"slices"
	"sync"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
)

// resumes is the address the resume table of s (Cache.Resumes) holds in each
// mark's slot, 0 for none.
func resumes(s *jit.Cache, marks ...uint32) []uintptr {
	table := unsafe.Slice((*uintptr)(s.Resumes()), jit.Rewinds)
	entries := make([]uintptr, len(marks))
	for i, mark := range marks {
		entries[i] = table[mark%jit.Rewinds]
	}
	return entries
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
	require.Equal(t, make([]uintptr, jit.Rewinds), unsafe.Slice((*uintptr)(s.Resumes()), jit.Rewinds))
}

func TestCache_Marks(t *testing.T) {
	s, other := jit.NewCache(1), jit.NewCache(1)
	t.Cleanup(func() {
		require.NoError(t, s.Close())
		require.NoError(t, other.Close())
	})

	first := s.Marks()
	require.Same(t, first, s.Marks())
	require.NotSame(t, s.Marks(), other.Marks())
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
	c := code(t, 0)
	require.True(t, s.Publish(c))
	require.Equal(t, c, s.Code(0))
	require.Nil(t, s.Code(-1))
	require.Nil(t, s.Code(2))
}

func TestCache_At(t *testing.T) {
	s := jit.NewCache(2)
	t.Cleanup(func() { require.NoError(t, s.Close()) })

	require.Nil(t, s.At(1, 12, true))
	body, loop := code(t, 1), osrCode(t, 1, 12)
	require.True(t, s.Publish(loop))
	require.Equal(t, loop, s.At(1, 12, true))
	// An OSR code is never a call target: it never reaches the ordinary
	// per-address publish path Code reads.
	require.Nil(t, s.Code(1))

	require.True(t, s.Publish(body))
	require.Equal(t, body, s.At(1, 0, false))
	require.Nil(t, s.At(1, 4, true))
}

func TestCache_Native(t *testing.T) {
	s := jit.NewCache(2)
	t.Cleanup(func() { require.NoError(t, s.Close()) })

	require.True(t, s.Publish(osrCode(t, 1, 12)))
	require.False(t, s.Native(1))
	require.True(t, s.Publish(code(t, 1)))
	require.True(t, s.Native(1))
}

func TestCache_Find(t *testing.T) {
	s := jit.NewCache(1)
	t.Cleanup(func() { require.NoError(t, s.Close()) })

	c := code(t, 0)
	require.True(t, s.Publish(c))

	require.Equal(t, c, s.Find(c.Entry()))
	require.Equal(t, c, s.Find(c.Entry()+3))
	require.Nil(t, s.Find(c.Entry()+4))
	require.Nil(t, s.Find(c.Entry()-1))

	o := osrCode(t, 0, 12)
	require.True(t, s.Publish(o))
	require.Equal(t, o, s.Find(o.Entry()))
}

func TestCache_Publish(t *testing.T) {
	t.Run("installs at its address", func(t *testing.T) {
		s := jit.NewCache(2)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := code(t, 1)
		require.True(t, s.Publish(c))
		require.Equal(t, c, s.Code(1))
	})

	t.Run("refuses and frees a second code at a published address", func(t *testing.T) {
		s := jit.NewCache(2)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		first := code(t, 0)
		require.True(t, s.Publish(first))

		stale := code(t, 0)
		require.False(t, s.Publish(stale))
		require.Equal(t, first, s.Code(0))
		require.NoError(t, stale.Free())
	})

	t.Run("enters each rewind entry of a code in its mark's slot, a later one taking a shared slot", func(t *testing.T) {
		s := jit.NewCache(2)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := code(t, 0, jit.Rewind{Mark: 1, Offset: 4}, jit.Rewind{Mark: 2, Offset: 8})
		require.True(t, s.Publish(c))
		require.Equal(t, []uintptr{c.Native() + 4, c.Native() + 8}, resumes(s, 1, 2))
		require.Same(t, c, s.Writer(2))
		require.Nil(t, s.Writer(3))

		later := code(t, 1, jit.Rewind{Mark: 1 + jit.Rewinds, Offset: 4})
		require.True(t, s.Publish(later))
		require.Equal(t, []uintptr{later.Native() + 4, later.Native() + 4}, resumes(s, 1, 1+jit.Rewinds))
		require.Nil(t, s.Writer(1))
		require.Same(t, later, s.Writer(1+jit.Rewinds))

		// The withdrawn code keeps the slot another code took.
		s.Invalidate(0, 0, false)
		require.Equal(t, []uintptr{later.Native() + 4, 0}, resumes(s, 1+jit.Rewinds, 2))
		require.Nil(t, s.Writer(2))
	})

	t.Run("enters the rewind entries of an OSR code until it is invalidated", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c, err := jit.NewCode(arm64.New(), 0, 12, true, jit.Assembly{Bytes: ret(), Rewinds: []jit.Rewind{{Mark: 1}}})
		require.NoError(t, err)
		require.True(t, s.Publish(c))
		require.Equal(t, []uintptr{c.Native()}, resumes(s, 1))

		s.Invalidate(0, 12, true)
		require.Equal(t, []uintptr{0}, resumes(s, 1))
		require.Nil(t, s.Writer(1))
	})

	t.Run("refuses an out-of-range address", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := code(t, 1)
		require.False(t, s.Publish(c))
		require.NoError(t, c.Free())
	})

	t.Run("installs an OSR code per (address, IP), leaving natives untouched", func(t *testing.T) {
		s := jit.NewCache(2)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := osrCode(t, 1, 12)
		require.True(t, s.Publish(c))
		require.Equal(t, c, s.At(1, 12, true))
		require.Nil(t, s.Code(1))
	})

	t.Run("refuses a second OSR publish at the same (address, IP)", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		first := osrCode(t, 0, 12)
		require.True(t, s.Publish(first))

		second := osrCode(t, 0, 12)
		require.False(t, s.Publish(second))
		require.Equal(t, first, s.At(0, 12, true))
		require.NoError(t, second.Free())
	})

	t.Run("distinguishes two OSR headers of the same function", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		a := osrCode(t, 0, 12)
		b := osrCode(t, 0, 40)
		require.True(t, s.Publish(a))
		require.True(t, s.Publish(b))
		require.Equal(t, a, s.At(0, 12, true))
		require.Equal(t, b, s.At(0, 40, true))
	})

	t.Run("installs an OSR code whose header sits at IP 0 as OSR, not as ordinary entry code", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := osrCode(t, 0, 0)
		require.True(t, s.Publish(c))
		require.Equal(t, c, s.At(0, 0, true))
		require.Nil(t, s.Code(0))
	})

	t.Run("publishes, invalidates, and reclaims safely from concurrent goroutines", func(t *testing.T) {
		s := jit.NewCache(4)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		var wg sync.WaitGroup
		for addr := range 4 {
			for range 2 {
				c := code(t, addr)
				wg.Add(1)
				go func(c *jit.Code) {
					defer wg.Done()
					s.Publish(c)
				}(c)
			}
			osr := osrCode(t, addr, 12)
			wg.Add(1)
			go func(c *jit.Code) {
				defer wg.Done()
				s.Publish(c)
				_ = s.At(addr, 12, true)
				s.Invalidate(addr, 12, true)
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

		c := code(t, 0)
		require.True(t, s.Publish(c))

		s.Invalidate(0, 0, false)
		require.Nil(t, s.Code(0))
		require.Equal(t, c, s.Find(c.Entry()))

		// Nothing is published at 0 anymore, so a new code installs.
		require.True(t, s.Publish(code(t, 0)))
	})

	t.Run("withdraws its rewind entries", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		require.True(t, s.Publish(code(t, 0, jit.Rewind{Mark: 1, Offset: 4})))
		s.Invalidate(0, 0, false)
		require.Equal(t, []uintptr{0}, resumes(s, 1))
	})

	t.Run("is a no-op when nothing is published", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		s.Invalidate(0, 0, false)
		require.Nil(t, s.Code(0))
	})

	t.Run("is a no-op out of range", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		require.NotPanics(t, func() {
			s.Invalidate(-1, 0, false)
			s.Invalidate(1, 0, false)
		})
	})
	t.Run("clears the published OSR code and keeps it findable while invalidated", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := osrCode(t, 0, 12)
		require.True(t, s.Publish(c))

		s.Invalidate(0, 12, true)
		require.Nil(t, s.At(0, 12, true))
		require.Equal(t, c, s.Find(c.Entry()))
	})

	t.Run("is a no-op when nothing is published at the loop header", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		s.Invalidate(0, 12, true)
		require.Nil(t, s.At(0, 12, true))
	})

	t.Run("leaves the other code of the function published", func(t *testing.T) {
		s := jit.NewCache(2)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		body, loop := code(t, 1), osrCode(t, 1, 12)
		require.True(t, s.Publish(body))
		require.True(t, s.Publish(loop))

		s.Invalidate(1, 12, true)
		require.Nil(t, s.At(1, 12, true))
		require.Equal(t, body, s.Code(1))
		s.Invalidate(1, 0, false)
		require.Nil(t, s.Code(1))
	})
}

func TestCache_Attach(t *testing.T) {
	s := jit.NewCache(1)
	t.Cleanup(func() { require.NoError(t, s.Close()) })

	c := code(t, 0)
	require.True(t, s.Publish(c))
	s.Invalidate(0, 0, false)

	// A reader attached after the invalidation never saw c.
	s.Attach()
	require.NoError(t, s.Reclaim())
	require.Nil(t, s.Find(c.Entry()))
}

func TestCache_Reclaim(t *testing.T) {
	t.Run("frees every invalidated code when no reader is attached", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })

		c := code(t, 0)
		require.True(t, s.Publish(c))
		s.Invalidate(0, 0, false)
		o := osrCode(t, 0, 12)
		require.True(t, s.Publish(o))
		s.Invalidate(0, 12, true)

		require.NoError(t, s.Reclaim())
		require.Nil(t, s.Find(c.Entry()))
		require.Nil(t, s.Find(o.Entry()))
	})

	t.Run("keeps an invalidated code until every attached reader quiesces after its invalidation", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		a, b := s.Attach(), s.Attach()

		c := code(t, 0)
		require.True(t, s.Publish(c))
		s.Invalidate(0, 0, false)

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
	require.True(t, s.Publish(code(t, 0)))
	osr := osrCode(t, 1, 12)
	require.True(t, s.Publish(osr))

	require.NoError(t, s.Close())
}

func TestReader_Find(t *testing.T) {
	t.Run("finds the code holding pc, whichever it found last", func(t *testing.T) {
		s := jit.NewCache(2)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		r := s.Attach()
		a, b := code(t, 0), osrCode(t, 1, 12)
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
		c := code(t, 0)
		require.True(t, s.Publish(c))
		require.Equal(t, c, r.Find(c.Entry()))

		s.Invalidate(0, 0, false)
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

	before := code(t, 0)
	require.True(t, s.Publish(before))
	s.Invalidate(0, 0, false)
	r.Quiesce()

	// Invalidated after r's quiescent point: r may still run it.
	after := code(t, 1)
	require.True(t, s.Publish(after))
	s.Invalidate(1, 0, false)

	require.NoError(t, s.Reclaim())
	require.Nil(t, s.Find(before.Entry()))
	require.Equal(t, after, s.Find(after.Entry()))
}

func TestReader_Detach(t *testing.T) {
	s := jit.NewCache(1)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	r := s.Attach()

	c := code(t, 0)
	require.True(t, s.Publish(c))
	s.Invalidate(0, 0, false)

	r.Detach()
	require.NoError(t, s.Reclaim())
	require.Nil(t, s.Find(c.Entry()))
}

// code returns a fresh, unpublished, non-OSR Code at address with
// rewind entries: RETs up to the last entry's offset.
func code(t *testing.T, address int, entries ...jit.Rewind) *jit.Code {
	t.Helper()
	n := 1
	for _, e := range entries {
		n = max(n, e.Offset/len(ret())+1)
	}
	c, err := jit.NewCode(arm64.New(), address, 0, false, jit.Assembly{Bytes: slices.Repeat(ret(), n), Rewinds: entries})
	require.NoError(t, err)
	return c
}

// osrCode returns a fresh, unpublished OSR Code at address rooted at ip.
func osrCode(t *testing.T, address, ip int) *jit.Code {
	t.Helper()
	c, err := jit.NewCode(arm64.New(), address, ip, true, jit.Assembly{Bytes: ret()})
	require.NoError(t, err)
	return c
}
