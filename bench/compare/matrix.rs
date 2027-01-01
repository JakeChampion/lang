fn run() -> i64 {
    let n = 400usize;
    let (mut a, mut b, mut c) = (vec![0f64; n * n], vec![0f64; n * n], vec![0f64; n * n]);
    let (a, b, c) = (&mut a[..], &mut b[..], &mut c[..]);
    let mut i = 0;
    while i < n * n {
        a[i] = (i % 7) as f64;
        b[i] = (i % 5) as f64;
        i += 1;
    }
    let mut rep = 0;
    while rep < 4 {
        let mut i = 0;
        while i < n {
            let mut k = 0;
            while k < n {
                let x = a[i * n + k];
                let mut j = 0;
                while j < n {
                    c[i * n + j] += x * b[k * n + j];
                    j += 1;
                }
                k += 1;
            }
            i += 1;
        }
        rep += 1;
    }
    let mut t = 0.0;
    let mut i = 0;
    while i < n * n {
        t += c[i];
        i += 1;
    }
    t as i64
}
fn main() {
    let a = run();
    println!("{}", a);
}
