fn run() -> i64 {
    let mut xs: Vec<i32> = Vec::new();
    let mut n = 0;
    while n < 20000 {
        xs.push(n);
        n += 1;
    }
    let xs = &xs[..];
    let mut t = 0i64;
    let mut r = 0i32;
    while r < 20000 {
        let mut i = 0usize;
        while i < xs.len() {
            t += (xs[i] ^ r) as i64;
            i += 1;
        }
        r += 1;
    }
    t
}
fn main() {
    let a = run();
    println!("{}", a);
}
