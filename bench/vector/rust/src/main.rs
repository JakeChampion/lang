//! `fern-vector-comparison RUNS` prints one line for each shape of
//! bench/vector/masks.fern: the least time in nanoseconds of RUNS masks by
//! zeno, the sum of the coverage, and the same two numbers for
//! ab_glyph_rasterizer. A mask has one byte for each pixel. The time has no
//! part for the path. ab_glyph_rasterizer has no stroke, so the line of a
//! stroke has 0 for its two numbers.
use std::hint::black_box;
use std::time::Instant;

use ab_glyph_rasterizer::{point, Rasterizer};
use zeno::{Cap, Command, Fill, Join, Mask, Stroke, Style, Vector};

fn circle(c: f32, r: f32) -> Vec<Command> {
    let k = r * 0.552_284_75;
    vec![
        Command::MoveTo(Vector::new(c + r, c)),
        Command::CurveTo(Vector::new(c + r, c + k), Vector::new(c + k, c + r), Vector::new(c, c + r)),
        Command::CurveTo(Vector::new(c - k, c + r), Vector::new(c - r, c + k), Vector::new(c - r, c)),
        Command::CurveTo(Vector::new(c - r, c - k), Vector::new(c - k, c - r), Vector::new(c, c - r)),
        Command::CurveTo(Vector::new(c + k, c - r), Vector::new(c + r, c - k), Vector::new(c + r, c)),
        Command::Close,
    ]
}

fn rect(x: f32, y: f32, w: f32, h: f32) -> Vec<Command> {
    vec![
        Command::MoveTo(Vector::new(x, y)),
        Command::LineTo(Vector::new(x + w, y)),
        Command::LineTo(Vector::new(x + w, y + h)),
        Command::LineTo(Vector::new(x, y + h)),
        Command::Close,
    ]
}

fn star() -> Vec<Command> {
    let mut out = vec![Command::MoveTo(Vector::new(0.0, 0.0))];
    for i in 0..200 {
        let t = i as f64 * 0.7;
        out.push(Command::LineTo(Vector::new((300.0 + 290.0 * t.cos()) as f32, (300.0 + 290.0 * t.sin()) as f32)));
    }
    out.push(Command::Close);
    out
}

fn sum(mask: &[u8]) -> u64 {
    mask.iter().map(|&b| b as u64).sum()
}

fn with_zeno(path: &[Command], style: Style, size: u32, runs: usize) -> (u128, u64) {
    let (mut least, mut total) = (u128::MAX, 0);
    for _ in 0..runs {
        let start = Instant::now();
        let mut mask = vec![0u8; (size * size) as usize];
        Mask::new(black_box(path)).style(style).size(size, size).render_into(&mut mask, None);
        least = least.min(start.elapsed().as_nanos());
        total = sum(&mask);
    }
    (least, total)
}

fn with_ab_glyph(path: &[Command], size: usize, runs: usize) -> (u128, u64) {
    let (mut least, mut total) = (u128::MAX, 0);
    for _ in 0..runs {
        let start = Instant::now();
        let mut r = Rasterizer::new(size, size);
        let (mut at, mut first) = (point(0.0, 0.0), point(0.0, 0.0));
        for command in black_box(path) {
            match *command {
                Command::MoveTo(p) => {
                    at = point(p.x, p.y);
                    first = at;
                }
                Command::LineTo(p) => {
                    r.draw_line(at, point(p.x, p.y));
                    at = point(p.x, p.y);
                }
                Command::QuadTo(c, p) => {
                    r.draw_quad(at, point(c.x, c.y), point(p.x, p.y));
                    at = point(p.x, p.y);
                }
                Command::CurveTo(c, d, p) => {
                    r.draw_cubic(at, point(c.x, c.y), point(d.x, d.y), point(p.x, p.y));
                    at = point(p.x, p.y);
                }
                Command::Close => {
                    r.draw_line(at, first);
                    at = first;
                }
            }
        }
        let mut mask = vec![0u8; size * size];
        r.for_each_pixel(|i, a| mask[i] = (a * 255.0 + 0.5) as u8);
        least = least.min(start.elapsed().as_nanos());
        total = sum(&mask);
    }
    (least, total)
}

fn main() {
    let runs: usize = std::env::args().nth(1).and_then(|n| n.parse().ok()).unwrap_or(1);
    let shapes = [(rect(0.5, 0.5, 599.0, 599.0), 600), (circle(300.0, 290.0), 600), (circle(12.0, 10.5), 24), (star(), 600)];
    for (path, size) in &shapes {
        let (first, covered) = with_zeno(path, Fill::NonZero.into(), *size, runs);
        let (second, also) = with_ab_glyph(path, *size as usize, runs);
        println!("{first} {covered} {second} {also}");
    }
    let dashes = [10.0, 5.0];
    let strokes = [
        (circle(300.0, 290.0), 600, *Stroke::new(4.0).cap(Cap::Round).join(Join::Round)),
        (circle(12.0, 10.5), 24, *Stroke::new(1.5).cap(Cap::Butt).join(Join::Miter).miter_limit(10.0)),
        (star(), 600, *Stroke::new(2.0).cap(Cap::Butt).join(Join::Miter).miter_limit(4.0)),
        (circle(300.0, 290.0), 600, *Stroke::new(3.0).cap(Cap::Butt).join(Join::Miter).miter_limit(4.0).dash(&dashes, 0.0)),
    ];
    for (path, size, stroke) in &strokes {
        let (first, covered) = with_zeno(path, (*stroke).into(), *size, runs);
        println!("{first} {covered} 0 0");
    }
}
