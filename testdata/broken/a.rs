use std::fmt;

/// Doc.
#[derive(Debug)]
struct A<'a> { s: &'a str, n: u32 }

fn f(x: &[u8]) -> Option<u32> {
    let s = "one";
    println!("{} {}", s, x[0]);
    if x.len() > 1 { return None; }
    Some(0x1F + g('c', "end")) // c
}

const N: u32 = 1;
