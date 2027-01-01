//go:build !(arm64 && (darwin || linux)) && !(amd64 && windows)

package host

import "github.com/siyul-park/minivm/internal/jit/compile"

// New reports false: this platform has no JIT backend.
func New() (compile.Machine, bool) {
	return nil, false
}
