//! `fern-css-inline RUNS SHEET DOCUMENT` prints the least time in
//! nanoseconds of RUNS runs of css-inline, and the size of its result.
//! The document gets the style sheet in a `style` element. A run reads
//! the document and the style sheet, gives each element the declarations
//! of its rules in a `style` attribute, and writes the document.
use std::time::Instant;

fn main() {
    let args: Vec<String> = std::env::args().collect();
    let runs: usize = args.get(1).and_then(|n| n.parse().ok()).unwrap_or(1);
    let sheet = std::fs::read_to_string(&args[2]).expect("the style sheet does not read");
    let document = std::fs::read_to_string(&args[3]).expect("the document does not read");
    let html = document.replacen("<head>", &format!("<head><style>{sheet}</style>"), 1);
    let inliner = css_inline::CssInliner::options().build();
    let mut best = u128::MAX;
    let mut size = 0;
    for _ in 0..runs {
        let start = Instant::now();
        let out = inliner.inline(&html).expect("the document does not inline");
        best = best.min(start.elapsed().as_nanos());
        size = out.len();
    }
    println!("{best} {size}");
}
