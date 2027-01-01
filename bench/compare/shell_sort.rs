fn run() -> (i32, i32, i32) {
    let n = 1000000i32;
    let mut a: Vec<i32> = Vec::new();
    let mut s = 12345i64;
    let mut q = 0;
    while q < n {
        s = (s * 1103515245 + 12345) & 2147483647;
        a.push(s as i32);
        q += 1;
    }
    let a = &mut a[..];
    let mut gap = n / 2;
    while gap > 0 {
        let mut i = gap;
        while i < n {
            let v = a[i as usize];
            let mut j = i;
            while j >= gap && a[(j - gap) as usize] > v {
                a[j as usize] = a[(j - gap) as usize];
                j -= gap;
            }
            a[j as usize] = v;
            i += 1;
        }
        gap /= 2;
    }
    (a[0], a[(n / 2) as usize], a[(n - 1) as usize])
}
fn main() {
    let (a, b, c) = run();
    println!("{} {} {}", a, b, c);
}
