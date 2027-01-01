#[inline(never)]
fn fib(n: i32) -> i32 {
    if n < 2 {
        return n;
    }
    fib(n - 1) + fib(n - 2)
}
fn run() -> i32 {
    fib(39)
}
fn main() {
    let a = run();
    println!("{}", a);
}
