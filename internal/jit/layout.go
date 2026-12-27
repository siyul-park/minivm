package jit

// ContinuationLayout is the interpreter's layout of a continuation, which
// only the interpreter can take: Itab is the first word of its heap value, Fn
// the offset of its host body, nil for a guest one, Held that of the heap
// reference its body depends on, Cursor that of its pointer to a built-in
// walker's cursor, State that of its state byte, Family that of the cursor's
// family byte, Iterator that of the cursor's types.MapIterator, Container
// that of the heap reference of the array it walks, and Pos that of the next
// index of an array walk. Mark is the offset of the word a native suspension
// records its tag in, 1 + the tag's bit (Deliverable), and Frames, Stack, and
// Prompts those of the slice headers of its suspended image, whose frames
// Frame lays out and whose prompts Prompt does. Fresh, Suspended, Running,
// and Consumed are its state bytes; a walker step starts from Fresh or
// Suspended and leaves Suspended. Map and Array are the family bytes of a map
// and an array walk.
type ContinuationLayout struct {
	Itab      uintptr
	Fn        uintptr
	Held      uintptr
	Cursor    uintptr
	State     uintptr
	Family    uintptr
	Iterator  uintptr
	Container uintptr
	Pos       uintptr
	Mark      uintptr
	Frames    uintptr
	Stack     uintptr
	Prompts   uintptr
	Frame     FrameLayout
	Prompt    PromptLayout
	Fresh     uint8
	Suspended uint8
	Running   uint8
	Consumed  uint8
	Map       uint8
	Array     uint8
}

// FrameLayout is the interpreter's layout of one captured frame of a suspended
// continuation: Size is its size, Addr and Ref the offsets of the function
// and reference native code checks a frame against, and Release (a byte),
// Mark (a 32-bit word), IP, and BP those of the scalar fields it writes.
type FrameLayout struct {
	Size    uintptr
	Addr    uintptr
	Ref     uintptr
	Release uintptr
	Mark    uintptr
	IP      uintptr
	BP      uintptr
}

// PromptLayout is the interpreter's layout of one inner prompt of a suspended
// continuation's image: Size is its size, FP, SP, and Cont the offsets of the
// scalar fields native code writes, Clause that of the pointer to its clause,
// and Site the offset, in that clause, of the word naming the RESUME it was
// decoded from, Function<<32 | IP past the RESUME, which native code checks
// a prompt against.
type PromptLayout struct {
	Size   uintptr
	FP     uintptr
	SP     uintptr
	Cont   uintptr
	Clause uintptr
	Site   uintptr
}
