//! `fern-css-color RUNS FILE...` prints one line for each file: the least
//! time in nanoseconds of RUNS passes of csscolorparser, the count of the
//! lines that it reads as colours, and the same two numbers for the colour
//! parser of cssparser. A pass reads each line of the file one time.
use std::hint::black_box;
use std::time::Instant;

fn main() {
    let args: Vec<String> = std::env::args().collect();
    let runs: usize = args.get(1).and_then(|n| n.parse().ok()).unwrap_or(1);
    for path in &args[2..] {
        let text = std::fs::read_to_string(path).expect("the file does not read");
        let lines: Vec<&str> = text.trim().split('\n').collect();
        let (mut first, mut second) = (u128::MAX, u128::MAX);
        let (mut found, mut parsed) = (0usize, 0usize);
        for _ in 0..runs {
            let start = Instant::now();
            found = lines.iter().filter(|line| csscolorparser::parse(black_box(line)).is_ok()).count();
            first = first.min(start.elapsed().as_nanos());
            let start = Instant::now();
            parsed = lines.iter().filter(|line| servo(black_box(line))).count();
            second = second.min(start.elapsed().as_nanos());
        }
        println!("{first} {found} {second} {parsed}");
    }
}

/// Is `text` a colour for the parser of cssparser?
fn servo(text: &str) -> bool {
    let mut input = cssparser::ParserInput::new(text);
    let mut parser = cssparser::Parser::new(&mut input);
    cssparser_color::Color::parse(&mut parser).is_ok()
}
