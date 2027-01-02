package interp

import (
	"encoding/binary"
	"fmt"
	"sort"

	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/atomics"
)

// rawMemory is the byte arena behind __alloc. A value's own memory is not
// in it, so a load or store must fall inside a live __alloc block.
type rawMemory struct {
	bytes   []byte
	blocks  []rawBlock
	free    map[int64][]int
	structs uint32
}

// structAddr is the address that `s as usize` gives: one number for each
// struct, from 4 GiB down, where no block is.
func (m *rawMemory) structAddr(s *Struct) (int64, error) {
	if s.addr == 0 {
		next := (m.structs + 1) * rawAlign
		if int64(next) > 1<<31 {
			return 0, fmt.Errorf("the interpreter has no address left for a struct")
		}
		m.structs++
		s.addr = -next
	}
	return int64(s.addr), nil
}

type rawBlock struct {
	off, size int64
	live      bool
}

// rawBase keeps the null address and the small integers out of the arena.
const (
	rawBase  = 0x10000
	rawAlign = 16
)

func rawSlot(n int64) int64 {
	return max(rawAlign, (n+rawAlign-1)&^(rawAlign-1))
}

func (m *rawMemory) alloc(n int64) int64 {
	slot := rawSlot(n)
	if m.free == nil {
		m.free = map[int64][]int{}
	}
	if idxs := m.free[slot]; len(idxs) > 0 {
		k := idxs[len(idxs)-1]
		m.free[slot] = idxs[:len(idxs)-1]
		b := &m.blocks[k]
		b.size, b.live = n, true
		clear(m.bytes[b.off : b.off+slot])
		return rawBase + b.off
	}
	off := int64(len(m.bytes))
	m.bytes = append(m.bytes, make([]byte, slot)...)
	m.blocks = append(m.blocks, rawBlock{off: off, size: n, live: true})
	return rawBase + off
}

func (m *rawMemory) block(addr int64) int {
	off := addr - rawBase
	if off < 0 || off >= int64(len(m.bytes)) {
		return -1
	}
	return sort.Search(len(m.blocks), func(k int) bool { return m.blocks[k].off > off }) - 1
}

// A null release is a no-op, as it is in the compiled runtime. A release of
// another address outside a block, or of a block twice, aborts as that
// runtime does.
func (m *rawMemory) release(name string, addr, n int64) error {
	if addr == 0 {
		return nil
	}
	k := m.block(addr)
	if k < 0 || m.blocks[k].off != addr-rawBase {
		return &Abort{CauseFreeRange, fmt.Sprintf("%s: address %#x is not the start of a block from __alloc", name, uint64(addr))}
	}
	b := &m.blocks[k]
	if !b.live {
		return &Abort{CauseDoubleFree, fmt.Sprintf("%s: the block at %#x is already free", name, uint64(addr))}
	}
	if b.size != n {
		return fmt.Errorf("%s: the block at %#x has %d bytes, not %d", name, uint64(addr), b.size, n)
	}
	b.live = false
	slot := rawSlot(n)
	m.free[slot] = append(m.free[slot], k)
	return nil
}

// span returns the n bytes at addr, which must lie inside one live block.
func (m *rawMemory) span(name string, addr, n int64) ([]byte, error) {
	if n < 0 {
		return nil, fmt.Errorf("%s: length %d is below zero", name, n)
	}
	if n == 0 {
		return nil, nil
	}
	k := m.block(addr)
	if k < 0 {
		return nil, fmt.Errorf("%s: address %#x is not in a block from __alloc; the interpreter has no layout for a value's own memory", name, uint64(addr))
	}
	b := m.blocks[k]
	if !b.live {
		return nil, fmt.Errorf("%s: address %#x is in a freed block", name, uint64(addr))
	}
	off := addr - rawBase
	if off+n > b.off+b.size {
		return nil, fmt.Errorf("%s: %d bytes at %#x run past the end of the %d-byte block at %#x", name, n, uint64(addr), b.size, uint64(rawBase+b.off))
	}
	return m.bytes[off : off+n], nil
}

func rawArgs(name string, args []Value, want int) ([]int64, error) {
	if len(args) != want {
		return nil, fmt.Errorf("%s: expected %d args, got %d", name, want, len(args))
	}
	out := make([]int64, want)
	for k, a := range args {
		n, ok := a.(Number)
		if !ok {
			return nil, fmt.Errorf("%s: arg %d must be a number, got %T", name, k+1, a)
		}
		out[k] = int64(n)
	}
	return out, nil
}

func builtinRawAlloc(ip *Interp, args []Value) (Value, error) {
	a, err := rawArgs("__alloc", args, 1)
	if err != nil {
		return nil, err
	}
	if a[0] < 0 {
		return nil, fmt.Errorf("__alloc: size %d is below zero", a[0])
	}
	return Number(ip.raw.alloc(a[0])), nil
}

func builtinRawFree(ip *Interp, args []Value) (Value, error) {
	a, err := rawArgs("__free", args, 2)
	if err != nil {
		return nil, err
	}
	return Void{}, ip.raw.release("__free", a[0], a[1])
}

func (i *Interp) bytesDataArgument(expr ast.Expr, env *env) ast.Expr {
	call, ok := expr.(*ast.Call)
	if !ok || len(call.Args) != 1 {
		return nil
	}
	id, ok := call.Callee.(*ast.Ident)
	if !ok || id.Name != "__bytes_data" {
		return nil
	}
	if _, bound := env.get(id.Name); bound && !id.Builtin {
		return nil
	}
	if _, defined := i.Funcs[id.Name]; defined {
		return nil
	}
	return call.Args[0]
}

func builtinRawMemcpyFromView(ip *Interp, args []Value) (Value, error) {
	const name = "__memcpy"
	dst, ok := args[0].(Number)
	n, sizeOK := args[2].(Number)
	if !ok || !sizeOK {
		return nil, fmt.Errorf("%s: destination and length must be numbers", name)
	}
	b, err := byteView(name, args[1])
	if err != nil {
		return nil, err
	}
	if n < 0 || int64(n) > int64(len(b)) {
		return nil, fmt.Errorf("%s: length %d exceeds source view bounds [0, %d]", name, n, len(b))
	}
	span, err := ip.raw.span(name, int64(dst), int64(n))
	if err != nil {
		return nil, err
	}
	copy(span, b[:n])
	return Void{}, nil
}

// A view shares the storage of its array, so the copy changes the array.
// The source is an address, or a view when fromView is true.
func builtinRawMemcpyToView(ip *Interp, args []Value, fromView bool) (Value, error) {
	const name = "__memcpy"
	dst, ok := args[0].(Array)
	if !ok {
		return nil, fmt.Errorf("%s: expected a [u8] destination, got %T", name, args[0])
	}
	n, ok := args[2].(Number)
	if !ok {
		return nil, fmt.Errorf("%s: length must be a number", name)
	}
	if n < 0 || int64(n) > int64(dst.Len()) {
		return nil, fmt.Errorf("%s: length %d exceeds destination view bounds [0, %d]", name, n, dst.Len())
	}
	if dst.b.ofString {
		return nil, fmt.Errorf("%s: the destination view has the bytes of a string", name)
	}
	span, err := ip.memcpySource(args[1], int64(n), fromView)
	if err != nil {
		return nil, err
	}
	if b, narrow := dst.Bytes(); narrow {
		copy(b, span)
		return Void{}, nil
	}
	elems := dst.Elems()
	for k, v := range span {
		elems[k] = Number(v)
	}
	return Void{}, nil
}

func (i *Interp) memcpySource(src Value, n int64, view bool) ([]byte, error) {
	const name = "__memcpy"
	if view {
		b, err := byteView(name, src)
		if err != nil {
			return nil, err
		}
		if n > int64(len(b)) {
			return nil, fmt.Errorf("%s: length %d exceeds source view bounds [0, %d]", name, n, len(b))
		}
		return b[:n], nil
	}
	at, ok := src.(Number)
	if !ok {
		return nil, fmt.Errorf("%s: source must be a number", name)
	}
	return i.raw.span(name, int64(at), n)
}

func builtinRawMemcpy(ip *Interp, args []Value) (Value, error) {
	a, err := rawArgs("__memcpy", args, 3)
	if err != nil {
		return nil, err
	}
	dst, err := ip.raw.span("__memcpy", a[0], a[2])
	if err != nil {
		return nil, err
	}
	src, err := ip.raw.span("__memcpy", a[1], a[2])
	if err != nil {
		return nil, err
	}
	if a[2] > 0 && a[0] < a[1]+a[2] && a[1] < a[0]+a[2] {
		return nil, fmt.Errorf("__memcpy: the %d bytes at %#x and at %#x overlap", a[2], uint64(a[0]), uint64(a[1]))
	}
	copy(dst, src)
	return Void{}, nil
}

func builtinRawMemset(ip *Interp, args []Value) (Value, error) {
	a, err := rawArgs("__memset", args, 3)
	if err != nil {
		return nil, err
	}
	dst, err := ip.raw.span("__memset", a[0], a[2])
	if err != nil {
		return nil, err
	}
	for k := range dst {
		dst[k] = byte(a[1])
	}
	return Void{}, nil
}

// The oracle serves secret pages from the raw arena. The arena is a Go slice
// that can move, so the oracle cannot lock it and answers ENOSYS.
func builtinSecretMap(ip *Interp, args []Value) (Value, error) {
	a, err := rawArgs("secret_map", args, 1)
	if err != nil {
		return nil, err
	}
	if a[0] <= 0 {
		return Number(-22), nil
	}
	return Number(ip.raw.alloc(a[0])), nil
}

func builtinSecretLock(_ *Interp, args []Value) (Value, error) {
	if _, err := rawArgs("secret_lock", args, 2); err != nil {
		return nil, err
	}
	return Number(-38), nil
}

func builtinSecretUnmap(ip *Interp, args []Value) (Value, error) {
	a, err := rawArgs("secret_unmap", args, 2)
	if err != nil {
		return nil, err
	}
	dst, err := ip.raw.span("secret_unmap", a[0], a[1])
	if err != nil {
		return nil, err
	}
	clear(dst)
	if err := ip.raw.release("secret_unmap", a[0], a[1]); err != nil {
		return nil, err
	}
	return Number(0), nil
}

func rawLoad(name string, width int64, decode func([]byte) int64) func(*Interp, []Value) (Value, error) {
	return func(ip *Interp, args []Value) (Value, error) {
		a, err := rawArgs(name, args, 1)
		if err != nil {
			return nil, err
		}
		b, err := ip.raw.span(name, a[0], width)
		if err != nil {
			return nil, err
		}
		return Number(decode(b)), nil
	}
}

func rawStore(name string, width int64, encode func([]byte, int64)) func(*Interp, []Value) (Value, error) {
	return func(ip *Interp, args []Value) (Value, error) {
		a, err := rawArgs(name, args, 2)
		if err != nil {
			return nil, err
		}
		b, err := ip.raw.span(name, a[0], width)
		if err != nil {
			return nil, err
		}
		encode(b, a[1])
		return Void{}, nil
	}
}

// atomicNext gives the word that each intrinsic writes, from the old word and
// the values. The interpreter runs one thread, so an atomic access is an
// ordinary one.
var atomicNext = map[string]func(old, mask int64, v []int64) int64{
	"__atomic_load":  func(old, _ int64, _ []int64) int64 { return old },
	"__atomic_store": func(_, _ int64, v []int64) int64 { return v[0] },
	"__atomic_swap":  func(_, _ int64, v []int64) int64 { return v[0] },
	"__atomic_add":   func(old, _ int64, v []int64) int64 { return old + v[0] },
	"__atomic_and":   func(old, _ int64, v []int64) int64 { return old & v[0] },
	"__atomic_or":    func(old, _ int64, v []int64) int64 { return old | v[0] },
	"__atomic_cas": func(old, mask int64, v []int64) int64 {
		if old == v[0]&mask {
			return v[1]
		}
		return old
	},
}

// atomicAccess reads the word at the address, writes the next word, and gives
// the old word with zeros above its width.
func atomicAccess(name string) func(*Interp, []Value) (Value, error) {
	values := map[string]int{"__atomic_load": 0, "__atomic_cas": 2}
	want, ok := values[name]
	if !ok {
		want = 1
	}
	return func(ip *Interp, args []Value) (Value, error) {
		if len(args) == 0 {
			return nil, fmt.Errorf("%s: %s", name, atomics.Wanted(name))
		}
		form, _ := args[0].(String)
		bits, ok := atomics.Permitted(name, string(form))
		if !ok {
			return nil, fmt.Errorf("%s: %s", name, atomics.Wanted(name))
		}
		a, err := rawArgs(name, args[1:], 1+want)
		if err != nil {
			return nil, err
		}
		b, err := ip.raw.span(name, a[0], int64(bits/8))
		if err != nil {
			return nil, err
		}
		word := make([]byte, 8)
		copy(word, b)
		old := int64(binary.LittleEndian.Uint64(word))
		mask := int64(^uint64(0) >> (64 - bits))
		if name != "__atomic_load" {
			binary.LittleEndian.PutUint64(word, uint64(atomicNext[name](old, mask, a[1:])))
			copy(b, word)
		}
		if name == "__atomic_store" {
			return Void{}, nil
		}
		return Number(old), nil
	}
}

func registerRawMemory(i *Interp) {
	le := binary.LittleEndian
	ptrBytes := int64(hostPtrBits / 8)
	loadPtr := func(b []byte) int64 { return int64(le.Uint64(b)) }
	storePtr := func(b []byte, v int64) { le.PutUint64(b, uint64(v)) }
	if ptrBytes == 4 {
		loadPtr = func(b []byte) int64 { return int64(le.Uint32(b)) }
		storePtr = func(b []byte, v int64) { le.PutUint32(b, uint32(v)) }
	}
	i.Builtins["__alloc"] = &Builtin{Fn: builtinRawAlloc}
	i.Builtins["__free"] = &Builtin{Fn: builtinRawFree}
	i.Builtins["secret_map"] = &Builtin{Fn: builtinSecretMap}
	i.Builtins["secret_lock"] = &Builtin{Fn: builtinSecretLock}
	i.Builtins["secret_unmap"] = &Builtin{Fn: builtinSecretUnmap}
	i.Builtins["__memcpy"] = &Builtin{Fn: builtinRawMemcpy}
	i.Builtins["__memset"] = &Builtin{Fn: builtinRawMemset}
	i.Builtins["__load_u8"] = &Builtin{Fn: rawLoad("__load_u8", 1, func(b []byte) int64 { return int64(b[0]) })}
	i.Builtins["__load_i32"] = &Builtin{Fn: rawLoad("__load_i32", 4, func(b []byte) int64 { return int64(int32(le.Uint32(b))) })}
	i.Builtins["__load_i64"] = &Builtin{Fn: rawLoad("__load_i64", 8, func(b []byte) int64 { return int64(le.Uint64(b)) })}
	i.Builtins["__load_ptr"] = &Builtin{Fn: rawLoad("__load_ptr", ptrBytes, loadPtr)}
	i.Builtins["__store_u8"] = &Builtin{Fn: rawStore("__store_u8", 1, func(b []byte, v int64) { b[0] = byte(v) })}
	i.Builtins["__store_i32"] = &Builtin{Fn: rawStore("__store_i32", 4, func(b []byte, v int64) { le.PutUint32(b, uint32(v)) })}
	i.Builtins["__store_i64"] = &Builtin{Fn: rawStore("__store_i64", 8, func(b []byte, v int64) { le.PutUint64(b, uint64(v)) })}
	i.Builtins["__store_ptr"] = &Builtin{Fn: rawStore("__store_ptr", ptrBytes, storePtr)}
	// No device answers the interpreter, so an MMIO access is an ordinary access.
	i.Builtins["__mmio_load8"] = &Builtin{Fn: rawLoad("__mmio_load8", 1, func(b []byte) int64 { return int64(b[0]) })}
	i.Builtins["__mmio_load16"] = &Builtin{Fn: rawLoad("__mmio_load16", 2, func(b []byte) int64 { return int64(le.Uint16(b)) })}
	i.Builtins["__mmio_load32"] = &Builtin{Fn: rawLoad("__mmio_load32", 4, func(b []byte) int64 { return int64(int32(le.Uint32(b))) })}
	i.Builtins["__mmio_load64"] = &Builtin{Fn: rawLoad("__mmio_load64", 8, func(b []byte) int64 { return int64(le.Uint64(b)) })}
	i.Builtins["__mmio_store8"] = &Builtin{Fn: rawStore("__mmio_store8", 1, func(b []byte, v int64) { b[0] = byte(v) })}
	i.Builtins["__mmio_store16"] = &Builtin{Fn: rawStore("__mmio_store16", 2, func(b []byte, v int64) { le.PutUint16(b, uint16(v)) })}
	i.Builtins["__mmio_store32"] = &Builtin{Fn: rawStore("__mmio_store32", 4, func(b []byte, v int64) { le.PutUint32(b, uint32(v)) })}
	i.Builtins["__mmio_store64"] = &Builtin{Fn: rawStore("__mmio_store64", 8, func(b []byte, v int64) { le.PutUint64(b, uint64(v)) })}
	// A raw memory access names an address the kernel owns; here it is the
	// interpreter's own memory.
	i.Builtins["__mem_load8"] = &Builtin{Fn: rawLoad("__mem_load8", 1, func(b []byte) int64 { return int64(b[0]) })}
	i.Builtins["__mem_load16"] = &Builtin{Fn: rawLoad("__mem_load16", 2, func(b []byte) int64 { return int64(le.Uint16(b)) })}
	i.Builtins["__mem_load32"] = &Builtin{Fn: rawLoad("__mem_load32", 4, func(b []byte) int64 { return int64(int32(le.Uint32(b))) })}
	i.Builtins["__mem_load64"] = &Builtin{Fn: rawLoad("__mem_load64", 8, func(b []byte) int64 { return int64(le.Uint64(b)) })}
	i.Builtins["__mem_store8"] = &Builtin{Fn: rawStore("__mem_store8", 1, func(b []byte, v int64) { b[0] = byte(v) })}
	i.Builtins["__mem_store16"] = &Builtin{Fn: rawStore("__mem_store16", 2, func(b []byte, v int64) { le.PutUint16(b, uint16(v)) })}
	i.Builtins["__mem_store32"] = &Builtin{Fn: rawStore("__mem_store32", 4, func(b []byte, v int64) { le.PutUint32(b, uint32(v)) })}
	i.Builtins["__mem_store64"] = &Builtin{Fn: rawStore("__mem_store64", 8, func(b []byte, v int64) { le.PutUint64(b, uint64(v)) })}
	for name := range atomicNext {
		i.Builtins[name] = &Builtin{Fn: atomicAccess(name)}
	}
	i.Builtins[atomics.Fence] = &Builtin{Fn: func(_ *Interp, _ []Value) (Value, error) { return Void{}, nil }}
	i.Builtins["__fence"] = &Builtin{Fn: func(_ *Interp, args []Value) (Value, error) {
		if _, err := rawArgs("__fence", args, 0); err != nil {
			return nil, err
		}
		return Void{}, nil
	}}
	for _, name := range []string{"__wfi", "__hvc", "__smc", "__boot_info", "__sysreg_read", "__sysreg_write", "__cache_clean", "__cache_flush", "__cache_sync_code", "__tlb_flush", "__tlb_flush_all", "__breakpoint", "__irq_mask", "__irq_unmask", "__irq_wait", "__irq_pending", "__user_run", "__secondary_entry", "__port_in8", "__port_in16", "__port_in32", "__port_out8", "__port_out16", "__port_out32"} {
		i.Builtins[name] = &Builtin{Fn: func(_ *Interp, _ []Value) (Value, error) {
			return nil, fmt.Errorf("%s: needs a kernel target", name)
		}}
	}
	i.Builtins["__ptr_width"] = &Builtin{Fn: func(_ *Interp, args []Value) (Value, error) {
		if _, err := rawArgs("__ptr_width", args, 0); err != nil {
			return nil, err
		}
		return Number(ptrBytes), nil
	}}
}
