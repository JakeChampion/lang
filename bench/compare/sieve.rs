fn run() -> i32 {
    let n = 5000000i32;
    let mut count = 0;
    let mut r = 0;
    while r < 8 {
        let mut a: Vec<u8> = Vec::new();
        let mut q = 0;
        while q <= n {
            a.push(1);
            q += 1;
        }
        let mut i = 2i32;
        let a = &mut a[..];
        while i * i <= n {
            if a[i as usize] == 1 {
                let mut j = i * i;
                while j <= n {
                    a[j as usize] = 0;
                    j += i;
                }
            }
            i += 1;
        }
        let mut k = 2 + r;
        while k <= n {
            if a[k as usize] == 1 {
                count += 1
            }
            k += 1;
        }
        r += 1;
    }
    count
}
fn main() {
    let a = run();
    println!("{}", a);
}
