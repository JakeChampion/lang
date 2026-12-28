//! `fern-css-comparison RUNS FILE...` prints one line for each file: the
//! least time in nanoseconds of RUNS parses of lightningcss, the count of
//! its top rules, the least time of RUNS passes of the tokenizer of
//! cssparser, and the count of its tokens. lightningcss also reads each
//! value. The tokenizer makes no rule.
use cssparser::{ParseError, Parser, ParserInput, Token};
use lightningcss::stylesheet::{ParserOptions, StyleSheet};
use std::time::Instant;

fn tokens(parser: &mut Parser) -> usize {
    let mut n = 0;
    loop {
        let opens = match parser.next_including_whitespace_and_comments() {
            Ok(token) => matches!(
                token,
                Token::Function(_) | Token::ParenthesisBlock | Token::SquareBracketBlock | Token::CurlyBracketBlock
            ),
            Err(_) => return n,
        };
        n += 1;
        if opens {
            let inner: Result<usize, ParseError<()>> = parser.parse_nested_block(|p| Ok(tokens(p)));
            n += inner.unwrap_or(0);
        }
    }
}

fn main() {
    let args: Vec<String> = std::env::args().collect();
    let runs: usize = args.get(1).and_then(|n| n.parse().ok()).unwrap_or(1);
    for file in args.iter().skip(2) {
        let text = std::fs::read_to_string(file).expect("the file does not read");
        let options = || ParserOptions { error_recovery: true, ..ParserOptions::default() };
        let mut parse = u128::MAX;
        let mut scan = u128::MAX;
        let mut rules = 0;
        let mut count = 0;
        for _ in 0..runs {
            let start = Instant::now();
            let sheet = StyleSheet::parse(&text, options()).expect("the style sheet does not parse");
            parse = parse.min(start.elapsed().as_nanos());
            rules = sheet.rules.0.len();
            let start = Instant::now();
            let mut input = ParserInput::new(&text);
            count = tokens(&mut Parser::new(&mut input));
            scan = scan.min(start.elapsed().as_nanos());
        }
        println!("{parse} {rules} {scan} {count}");
    }
}
