fn run() -> (i64, i64) {
    let (mut best, mut sum) = (0i64, 0i64);
    let mut i = 1i64;
    while i < 1500000 {
        let mut n = i;
        let mut c = 0i64;
        while n != 1 {
            if n & 1 == 0 {
                n >>= 1
            } else {
                n = n * 3 + 1
            }
            c += 1;
        }
        if c > best {
            best = c
        }
        sum += c;
        i += 1;
    }
    (best, sum)
}
fn main() {
    let (a, b) = run();
    println!("{} {}", a, b);
}
