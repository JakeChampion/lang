fn run() -> i64 {
    let mut total = 0i64;
    let mut py = 0;
    while py < 600 {
        let mut px = 0;
        while px < 600 {
            let cr = px as f64 / 300.0 - 1.5;
            let ci = py as f64 / 300.0 - 1.0;
            let (mut zr, mut zi) = (0f64, 0f64);
            let mut it = 0;
            while it < 500 && zr * zr + zi * zi <= 4.0 {
                let t = zr * zr - zi * zi + cr;
                zi = 2.0 * zr * zi + ci;
                zr = t;
                it += 1;
            }
            total += it as i64;
            px += 1;
        }
        py += 1;
    }
    total
}
fn main() {
    let a = run();
    println!("{}", a);
}
