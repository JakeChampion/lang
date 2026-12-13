package e2ecompiler

import "testing"

// Each function tests one value against four constants or more, with == or !=. The native
// backends make each chain of 64 entries or fewer one bit test, and main
// compares each answer with a test of one constant at a time.
const orChainSource = `
@noinline function kinds(k: i32): boolean {
    return k == 11 || k == 12 || k == 17 || k == 18 || k == 48 || k == 49 || k == 50 || k == 51 || k == 56 || k == 59 || k == 60;
}

@noinline function negatives(k: i32): boolean {
    return k == -3 || -1 == k || k == 2 || k == 4 || k == -3;
}

@noinline function widest(k: i32): boolean {
    return k == 0 || k == 1 || k == 2 || k == 62 || k == 63 || k == 5;
}

@noinline function too_wide(k: i32): boolean {
    return k == 0 || k == 1 || k == 2 || k == 63 || k == 64 || k == 5;
}

@noinline function not_any(k: i32): boolean {
    return k != 3 && k != 4 && k != 8 && k != 9 && k != 20;
}

@noinline function picked(k: i32, a: i32, b: i32): i32 {
    return if (k == 5 || k == 7 || k == 9 || k == 11) { a } else { b };
}

@noinline function one_at_a_time(k: i32, set: i32[]): boolean {
    for c in set {
        if (k == c) {
            return true;
        }
    }
    return false;
}

function check(k: i32): i32 {
    if (kinds(k) != one_at_a_time(k, [11, 12, 17, 18, 48, 49, 50, 51, 56, 59, 60])) {
        return 1;
    }
    if (negatives(k) != one_at_a_time(k, [-3, -1, 2, 4])) {
        return 2;
    }
    if (widest(k) != one_at_a_time(k, [0, 1, 2, 62, 63, 5])) {
        return 3;
    }
    if (too_wide(k) != one_at_a_time(k, [0, 1, 2, 63, 64, 5])) {
        return 4;
    }
    if (not_any(k) == one_at_a_time(k, [3, 4, 8, 9, 20])) {
        return 6;
    }
    let want = if (one_at_a_time(k, [5, 7, 9, 11])) { k * 2 } else { k - 1 };
    if (picked(k, k * 2, k - 1) != want) {
        return 5;
    }
    return 0;
}

function main(): i32 {
    let keys: i32[] = [-2147483648, -2147483647, 2147483647, 2147483646, -2147483637, 4294967 * 500];
    for k in -200..200 {
        keys = keys.append(k);
    }
    for k in keys {
        let bad = check(k);
        if (bad != 0) {
            return bad;
        }
    }
    return 0;
}
`

func TestSelfHostOrChainSwitch(t *testing.T) {
	selfHostRunOnEveryTarget(t, orChainSource)
}
