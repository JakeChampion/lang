# Page tables

This module builds the page tables of a kernel, with frames from `std/frames`, and makes them the active translation. A kernel maps its RAM as ordinary memory and the registers of its devices as device memory. An address outside both faults, so a stray pointer cannot reach a device through ordinary memory (`docs/BARE-METAL-PLAN.md`, milestone 3). The mapping is an identity mapping: each address translates to itself.

## The two formats

Both ISAs walk four levels of 512 entries, 4096 bytes each, and index them with the same bits of the address. The formats differ in the descriptor. On arm64, a table entry is the table address with the low bits 3. A block at level 2 carries the attributes alone, and a page at level 3 adds bit 1. Attribute index 1 of `MAIR_EL1` is the Normal memory of the reset entry, and index 0 is Device-nGnRnE. A device descriptor is execute-never.

On x86-64, a table entry is present, writable and user-accessible. The leaf decides the access: a 2 MiB page at level 2 adds the page-size bit, and a device page sets the cache-disable and write-through bits.

## User mappings

`map_user` maps a range of a process. Each virtual page translates to a page of physical frames, and user code at EL0 or ring 3 can reach it. The kernel's own mapping stays kernel-only. Thus a process that loads a kernel address takes a fault.

On arm64 a user page has AP 01 (read and write at both levels) or AP 11 (read-only at both levels), and it is PXN, so the kernel never runs user code. A user page that is not executable is also UXN. On x86-64 a user page sets the U/S bit, and the R/W bit when it is writable. A user page that is not executable sets the NX bit, which the reset entry enables in `EFER`.

`leaf` gives the translation of one address: the physical address and the access. A kernel uses it to check a pointer that a process gives it, and to read and write the process's memory through the identity mapping. `protect_user` changes the access of the user pages of a range. A page with no access keeps its frame in its entry with the valid bit clear. The walker then ignores the entry, and a later `protect_user` can give the access back.

`unmap_user` removes the user pages of a range and gives back their frames. It first makes each entry invalid and flushes the TLB. Thus no core can reach a frame that a different owner gets. On arm64 the flush reaches each core. On x86-64 it reaches only the core that runs it, and a kernel there has one core. `unmap_user` keeps the tables.

The three functions walk the tables and allocate no frame. A page that no entry maps is not changed, so a process can reserve a range and get its frames when it first touches them.

`free_user` gives back the frames of a mapping: each table, and the frame of each user page. The frames of the kernel mapping stay in use. The mapping must not be the active translation when a kernel frees it.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<constants>>

<<pub struct Tables>>

<<walk>>

<<split>>

<<lookup>>

<<activate>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module builds and activates the page tables of a kernel.
```

### `dependencies`

```fern
<<dependencies>>=
import "std/frames";
import "std/option";
```

### `constants`

```fern
<<constants>>=
pub const PAGE_BYTES: usize = 4096;

pub const BLOCK_BYTES: usize = 2097152;

const ENTRY_BYTES: usize = 8;

const ENTRIES: usize = 512;

const ZERO: usize = 0;

const ONE: usize = 1;

// The descriptor of ordinary memory, and of device memory, on this ISA.
function normal_attr(): i64 {
  if target_arch() == "arm64" {
    return 0x40000000000705i64;
  }
  3i64
}

function device_attr(): i64 {
  if target_arch() == "arm64" {
    return 0x60000000000401i64;
  }
  0x1bi64
}

// A table entry, a block at level 2, and a page at level 3. On x86-64 a table
// entry lets a user page below it be reached: the leaf decides the access.
function table_entry(table: usize): i64 {
  if target_arch() == "arm64" {
    return table as i64 | 3i64;
  }
  table as i64 | 7i64
}

// The descriptor of a user page of normal memory.
function user_attr(write: bool, exec: bool): i64 {
  if target_arch() == "arm64" {
    // AF, inner shareable, Normal (index 1), PXN; AP 01 or AP 11; UXN unless exec.
    let attr = 0x20000000000705i64;
    if write {
      attr |= 0x40i64;
    } else {
      attr |= 0xc0i64;
    }
    if !exec {
      attr |= 0x40000000000000i64;
    }
    return attr;
  }
  // Present and user, R/W when writable, and NX (bit 63) unless exec.
  let attr = 5i64;
  if write {
    attr = 7i64;
  }
  if !exec {
    attr |= 1i64 << 63i64;
  }
  attr
}

function block_entry(address: usize, attr: i64): i64 {
  if target_arch() == "arm64" {
    return address as i64 | attr;
  }
  address as i64 | attr | 0x80i64
}

function page_entry(address: usize, attr: i64): i64 {
  if target_arch() == "arm64" {
    return address as i64 | attr | 2i64;
  }
  address as i64 | attr
}
```

### `pub struct Tables`

`Tables` is opaque, so only `new` builds one. `root` reads the physical address of the root table.

```fern
<<pub struct Tables>>=
pub opaque struct Tables { root: usize, frames: frames.Frames }

// The physical address of the root table.
pub function (m: Tables) root(): usize {
  m.root
}

// An empty mapping, with its root table in a frame of `f`, or None when `f`
// has no frame.
pub function new(f: frames.Frames): Option[Tables] {
  let Some(root) = f.alloc() else {
    return None;
  };
  clear(root);
  Some(Tables { root: root, frames: f })
}

// Maps [start, start + len) as ordinary memory. False when the range is not
// page aligned or when the frames ran out.
pub function (m: Tables) map_normal(start: usize, len: usize): bool {
  m.map_range(start, len, normal_attr())
}

// Maps [start, start + len) as device memory.
pub function (m: Tables) map_device(start: usize, len: usize): bool {
  m.map_range(start, len, device_attr())
}

// Maps the user pages [va, va + len) to the physical pages from pa, for code
// at EL0 or ring 3. False when a bound is not page aligned or when the frames
// ran out.
pub function (m: Tables) map_user(va: usize, pa: usize, len: usize, write: bool, exec: bool): bool {
  if va % PAGE_BYTES != ZERO || pa % PAGE_BYTES != ZERO || len % PAGE_BYTES != ZERO {
    return false;
  }
  let attr = user_attr(write, exec);
  let at = ZERO;
  while at < len {
    if !m.map_page(va + at, pa + at, attr) {
      return false;
    }
    at += PAGE_BYTES;
  }
  true
}

function clear(table: usize): () {
  unsafe {
    let i = ZERO;
    while i < ENTRIES {
      __store_i64(table + i * ENTRY_BYTES, 0i64);
      i += ONE;
    }
  }
}
```

### `walk`

`map_range` takes a 2 MiB block wherever the address and the rest of the range allow one, and 4 KiB pages elsewhere. A level that has no table yet gets one from the frames.

```fern
<<walk>>=
function index(address: usize, level: i32): usize {
  let shift = 39 - 9 * level;
  address >> shift as usize & ENTRIES - ONE
}

// The table at `level` + 1 under the entry of `address` in `table`, made
// when absent. A block at level 2 splits into a table of its pages, so a
// page inside it can change on its own. 0 when the frames ran out.
function (m: Tables) next_table(table: usize, address: usize, level: i32): usize {
  unsafe {
    let at = table + index(address, level) * ENTRY_BYTES;
    let entry = __load_i64(at);
    if is_table(entry) {
      return entry as usize & 0xfffffffff000 as usize;
    }
    let Some(fresh) = m.frames.alloc() else {
      return ZERO;
    };
    if (entry & 1i64) != 0i64 {
      split(fresh, entry);
    } else {
      clear(fresh);
    }
    __store_i64(at, table_entry(fresh));
    return fresh;
  }
}

// Maps the one page at va to pa.
function (m: Tables) map_page(va: usize, pa: usize, attr: i64): bool {
  let l1 = m.next_table(m.root, va, 0);
  if l1 == ZERO {
    return false;
  }
  let l2 = m.next_table(l1, va, 1);
  if l2 == ZERO {
    return false;
  }
  let l3 = m.next_table(l2, va, 2);
  if l3 == ZERO {
    return false;
  }
  unsafe {
    __store_i64(l3 + index(va, 3) * ENTRY_BYTES, page_entry(pa, attr));
  }
  true
}

function (m: Tables) map_range(start: usize, len: usize, attr: i64): bool {
  if start % PAGE_BYTES != ZERO || len % PAGE_BYTES != ZERO {
    return false;
  }
  let end = start + len;
  let at = start;
  while at < end {
    let l1 = m.next_table(m.root, at, 0);
    if l1 == ZERO {
      return false;
    }
    let l2 = m.next_table(l1, at, 1);
    if l2 == ZERO {
      return false;
    }
    unsafe {
      if at % BLOCK_BYTES == ZERO && end - at >= BLOCK_BYTES && !is_table(__load_i64(l2 + index(at, 2) * ENTRY_BYTES)) {
        __store_i64(l2 + index(at, 2) * ENTRY_BYTES, block_entry(at, attr));
        at += BLOCK_BYTES;
      } else {
        let l3 = m.next_table(l2, at, 2);
        if l3 == ZERO {
          return false;
        }
        __store_i64(l3 + index(at, 3) * ENTRY_BYTES, page_entry(at, attr));
        at += PAGE_BYTES;
      }
    }
  }
  true
}
```

### `split`

A level 2 entry is a table or a block. On arm64 a table has bit 1 set and a block has it clear. On x86-64 a block has the page-size bit, and a table does not. `split` fills a fresh table with the 512 pages of a block, with the attributes of the block. One page can then change on its own. A range that is already mapped can thus change its memory type page by page, which `std/dma` does.

After a change to the active mapping, `flush` drops every translation that the core cached. A change that only adds translations needs less: an entry that was invalid is in no TLB, so `publish` is a barrier alone. A kernel that pages in the memory of a process on each fault uses `publish`.

```fern
<<split>>=
function is_table(entry: i64): bool {
  if (entry & 1i64) == 0i64 {
    return false;
  }
  if target_arch() == "arm64" {
    return (entry & 2i64) != 0i64;
  }
  (entry & 0x80i64) == 0i64
}

// The attributes of a block, without its address and without the bit that
// makes it a block.
function block_attr(entry: i64): i64 {
  let attr = entry & 0xffff000000000fffu64 as i64;
  if target_arch() == "arm64" {
    return attr;
  }
  attr & (0x7fi64 | 0xffff000000000f00u64 as i64)
}

function split(table: usize, block: i64): () {
  unsafe {
    let base = block as usize & 0xffffffe00000 as usize;
    let attr = block_attr(block);
    let i = ZERO;
    while i < ENTRIES {
      __store_i64(table + i * ENTRY_BYTES, page_entry(base + i * PAGE_BYTES, attr));
      i += ONE;
    }
  }
}

// Makes entries that a change only added visible to the walker. An entry that
// was invalid is in no TLB, so the change needs a barrier and no
// invalidation.
pub function (m: Tables) publish(): () {
  unsafe {
    __fence();
  }
}

// Drops every translation that the core cached, after a change to the active
// mapping.
pub function (m: Tables) flush(): () {
  unsafe {
    __fence();
    __tlb_flush_all();
  }
}
```

### `lookup`

```fern
<<lookup>>=
// The translation of a page, and its access. valid is false for a page whose
// entry keeps a frame with no access.
pub struct Leaf { physical: usize, valid: bool, user: bool, write: bool, exec: bool }

function is_block(entry: i64, level: i32): bool {
  level > 0 && (entry & 1i64) != 0i64 && !is_table(entry)
}

function decode(entry: i64, va: usize, size: usize): Leaf {
  let frame = entry as usize & 0xffffffffff000 as usize & ~(size - ONE);
  let valid = (entry & 1i64) != 0i64;
  if target_arch() == "arm64" {
    let user = (entry & 0x40i64) != 0i64;
    let never = 0x20000000000000i64;
    if user {
      never = 0x40000000000000i64;
    }
    return Leaf { physical: frame + (va & size - ONE), valid: valid, user: user, write: (entry & 0x80i64) == 0i64, exec: (entry & never) == 0i64 };
  }
  Leaf { physical: frame + (va & size - ONE), valid: valid, user: (entry & 4i64) != 0i64, write: (entry & 2i64) != 0i64, exec: entry >= 0i64 }
}

// The address of the level 3 entry of va, or 0 when a level above has no
// table for it.
function (m: Tables) slot(va: usize): usize {
  let table = m.root;
  let level = 0;
  while level < 3 {
    unsafe {
      let entry = __load_i64(table + index(va, level) * ENTRY_BYTES);
      if !is_table(entry) {
        return ZERO;
      }
      table = entry as usize & 0xfffffffff000 as usize;
    }
    level += 1;
  }
  table + index(va, 3) * ENTRY_BYTES
}

// The translation of va, or None when no entry maps it.
pub function (m: Tables) leaf(va: usize): Option[Leaf] {
  let table = m.root;
  let level = 0;
  let size = 0x8000000000 as usize;
  while level < 3 {
    size >>= 9 as usize;
    unsafe {
      let entry = __load_i64(table + index(va, level) * ENTRY_BYTES);
      if is_block(entry, level) {
        return Some(decode(entry, va, size));
      }
      if !is_table(entry) {
        return None;
      }
      table = entry as usize & 0xfffffffff000 as usize;
    }
    level += 1;
  }
  unsafe {
    let entry = __load_i64(table + index(va, 3) * ENTRY_BYTES);
    if entry == 0i64 {
      return None;
    }
    return Some(decode(entry, va, PAGE_BYTES));
  }
}

// Returns each table frame, and the frame of each user page, to the frames.
pub function (m: Tables) free_user(): () {
  m.free_table(m.root, 0);
}

function (m: Tables) free_table(table: usize, level: i32): () {
  let i = ZERO;
  while i < ENTRIES {
    unsafe {
      let entry = __load_i64(table + i * ENTRY_BYTES);
      if level < 3 && is_table(entry) {
        m.free_table(entry as usize & 0xfffffffff000 as usize, level + 1);
      } else if level == 3 && entry != 0i64 {
        let page = decode(entry, ZERO, PAGE_BYTES);
        if page.user {
          let freed = m.frames.free(page.physical);
        }
      }
    }
    i += ONE;
  }
  let freed = m.frames.free(table);
}

// Makes the entry of each user page of [va, end) invalid, or with drop gives
// back the frame and clears the entry. A range with no level 3 table has no
// page, so the walk skips it. The skip stops at end, because the next block of
// the last block is address 0.
function (m: Tables) sweep_user(va: usize, end: usize, drop: bool): () {
  let at = va;
  while at < end {
    let entry = m.slot(at);
    if entry == ZERO {
      let rest = BLOCK_BYTES - at % BLOCK_BYTES;
      if rest >= end - at {
        return;
      }
      at += rest;
      continue;
    }
    unsafe {
      let v = __load_i64(entry);
      let page = decode(v, ZERO, PAGE_BYTES);
      if v != 0i64 && page.user {
        if drop {
          let freed = m.frames.free(page.physical);
        }
        __store_i64(entry, if drop { 0i64 } else { v & ~1i64 });
      }
    }
    at += PAGE_BYTES;
  }
}

// Removes the user pages of [va, va + len) and gives their frames back. A page
// of the kernel stays. False when a bound is not page aligned, or when the
// range goes past the last address.
pub function (m: Tables) unmap_user(va: usize, len: usize): bool {
  if va % PAGE_BYTES != ZERO || len % PAGE_BYTES != ZERO || va + len < va {
    return false;
  }
  m.sweep_user(va, va + len, false);
  m.flush();
  m.sweep_user(va, va + len, true);
  true
}

// Gives the user pages of [va, va + len) the access of read, write and exec.
// A page that no entry maps does not change. False when a bound is not page
// aligned or when the range holds a page that is not a user page. The caller
// flushes the TLB.
pub function (m: Tables) protect_user(va: usize, len: usize, read: bool, write: bool, exec: bool): bool {
  if va % PAGE_BYTES != ZERO || len % PAGE_BYTES != ZERO {
    return false;
  }
  let attr = user_attr(write, exec);
  if !read {
    attr &= ~1i64;
  }
  let at = va;
  while at < va + len {
    match m.leaf(at) {
      Some(page) => {
        let entry = m.slot(at);
        if !page.user || entry == ZERO {
          return false;
        }
        unsafe {
          __store_i64(entry, page_entry(page.physical, attr));
        }
      },
      None => {}
    }
    at += PAGE_BYTES;
  }
  true
}
```

### `activate`

`activate` makes the mapping the active translation of the core. The mapping has to hold the code, the stack and the heap of the kernel, because the core keeps running from them. On arm64, a full barrier orders the table writes before the walker reads them. Then the write of `TTBR0_EL1` takes effect at once, and the TLB drops every old translation. On x86-64, the write of `CR3` does both. `active_root` reads the root of the active translation back.

```fern
<<activate>>=
pub function (m: Tables) activate(): () {
  unsafe {
    if target_arch() == "arm64" {
      __fence();
      __sysreg_write("ttbr0_el1", m.root as i64);
      __tlb_flush_all();
    } else {
      __sysreg_write("cr3", m.root as i64);
    }
  }
}

pub function active_root(): usize {
  unsafe {
    if target_arch() == "arm64" {
      return __sysreg_read("ttbr0_el1") as usize & 0xfffffffff000 as usize;
    }
    return __sysreg_read("cr3") as usize & 0xfffffffff000 as usize;
  }
}
```
