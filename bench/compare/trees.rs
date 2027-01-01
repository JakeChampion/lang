struct T {
    l: Option<Box<T>>,
    r: Option<Box<T>>,
}
fn make(d: i32) -> Option<Box<T>> {
    if d == 0 {
        return None;
    }
    Some(Box::new(T {
        l: make(d - 1),
        r: make(d - 1),
    }))
}
fn check(t: &Option<Box<T>>) -> i32 {
    match t {
        None => 1,
        Some(b) => 1 + check(&b.l) + check(&b.r),
    }
}
fn run() -> i64 {
    let mut s = 0i64;
    for _ in 0..40 {
        s += check(&make(18)) as i64;
    }
    s
}
fn main() {
    let a = run();
    println!("{}", a);
}
