package e2eharness

const BufByteRangeProgram = `import "std/builder";
function matches(out: u8[], at: i32, lo: i32, n: i32): bool {
    let i: i32 = 0;
    while (i < n) {
        if (out[at + i] != (lo + i) as u8) { return false; }
        i = i + 1;
    }
    return true;
}
function main(): i32 {
    let bytes: u8[] = __alloc_u8(256);
    let i: i32 = 0;
    while (i < bytes.len()) { bytes = bytes.with(i, i as u8); i = i + 1; }
    let saved: u8[] = bytes;
    let h = builder.new(1);
    let other = builder.new(0);
    let empty: u8[] = [];
    h.push_bytes_range(empty, 0 - 2147483647 - 1, 2147483647);
    h.push_bytes_range(bytes, 2147483647, 0 - 2147483647 - 1);
    h.push_bytes_range(bytes, -9, -1);
    h.push_bytes_range(bytes, 9, 4);
    h.push_bytes_range(bytes, 300, 400);
    if (h.len() != 0) { return 1; }
    h.push_byte(99);
    h.push_bytes_range(bytes, 0 - 2147483647 - 1, 2147483647);
    let k: i32 = 0;
    while (k <= 40) {
        h.push_bytes_range(bytes, k % 7, k % 7 + k);
        k = k + 1;
    }
    other.push_bytes_range(bytes, 254, 300);
    let out: u8[] = h.take_bytes();
    let tail: u8[] = other.take_bytes();
    if (out.len() != 1077 || out[0] != 99 || !matches(out, 1, 0, 256)) { return 2; }
    if (tail.len() != 2 || tail[0] != 254 || tail[1] != 255) { return 3; }
    let at: i32 = 257;
    k = 0;
    while (k <= 40) {
        if (!matches(out, at, k % 7, k)) { return 4; }
        at = at + k;
        k = k + 1;
    }
    if (h.len() != 0) { return 5; }
    k = 0;
    while (k < 513) { h.push_bytes_range(bytes, 0, 256); k = k + 1; }
    bytes = bytes.with(0, 88 as u8);
    let big: u8[] = h.take_bytes();
    h.push_bytes_range(bytes, 0, 1);
    let changed: u8[] = h.take_bytes();
    if (changed.len() != 1 || changed[0] != 88 || saved[0] != 0 || out[1] != 0) { return 6; }
    if (big.len() != 131328) { return 7; }
    i = 0;
    while (i < big.len()) { if (big[i] != (i % 256) as u8) { return 8; } i = i + 1; }
    return 0;
}`
