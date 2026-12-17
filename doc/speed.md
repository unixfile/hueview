# Languages and speed

Lexing time in µs a line, measured in dirview:

| Language | hueview | chroma |
|---|---|---|
| Go | 0.2 | 37 |
| Python | 0.7 | 68 |
| JavaScript | 1.0 | 32 |
| TypeScript | 0.9 | 21 |
| C | 0.9 | 37 |
| JSON | 0.3 | 9 |
| Rust | 0.7 | 58 |
| Java | 1.6 | 48 |
| CSS | 1.2 | 66 |
| YAML | 0.6 | 23 |
| Ruby | 0.6 | 38 |
| PHP | 0.5 | 18 |
| C# | 0.6 | 17 |
| Kotlin | 1.2 | 31 |
| Nix | 2.5 | 45 |
| TOML | 0.2 | 5 |
| Make | 1.6 | 42 |
| Lua | 0.5 | 19 |
| HTML | 0.1 | 2 |
| Markdown | 0.8 | 140 |
| XML | 0.5 | 8 |

Shell, C++, MySQL and Dockerfile have lexers too, not yet timed. The Go, Python and JavaScript figures come from one file each: server.go, argparse.py and jquery.js. Markdown's and XML's come from `huvu --time` on one file each: one of Node's changelogs, CHANGELOG_V12.md, 6,456 lines, and the XML 1.0 recommendation in Debian's libxml-parser-perl, 4,197 lines.

Each lexer but Go's follows chroma's rule file for its language, quirks included; Go's uses the standard library's scanner and types its tokens as chroma does. A check on 2026-12-17 compared the token type of every byte with chroma's over 33,638 files, 136 MB, in the 24 languages but Go. Only Go blocks in four Markdown files differed, outside the departures below; each holds broken code. The corpus came from one machine's system files and package caches, so some languages are thin: 33 Rust files, 32 Java, 12 C#, seven Nix and one Kotlin. An earlier check in dirview, on 2026-12-09, covered 466 MB but compared only about 20 groups of types. It missed that the Python and JavaScript lexers gave a plain string type where chroma names the quote, and that Python's gave `self`, exceptions and `%s` the types of other names and text.

Go's lexer was checked the same day over 27,313 files, 384 MB, Go's own source tree among them. It differed only on 4,974 bytes in these departures, where tree-sitter's Go grammar shows chroma wrong:

- A number that chroma's rules split lexes as one. Chroma has no rule for the prefixes `0o` and `0B`, hexadecimal floats like `0x1p-2`, floats with underscores or with nothing between the point and the exponent, like `1_000.5` and `1.e3`, octals like `0_7`, and imaginary numbers like `0x3i` and `1.5e3i`.
- A function whose name starts with a letter outside ASCII lexes as a function; chroma gives it the type of any other name.
- A comment runs to its `*/`. Chroma also ends it at a `*`, a backslash and a line break before a `/`.

Broken Go differs too, as in Go itself: a string without its closing quote ends with its line, where chroma runs on to the next quote in the file, and a raw string without its closing backquote takes the rest of the file, where chroma marks the backquote as an error and goes on.

Chroma lexes a raw string as a Go template, and hueview follows it, quirks included: `1` in `{{1}}` is a name, and only `-1` is a number.

Markdown's lexer was checked on 2026-12-16 over 2,876 files, 35 MB, by group for fenced code and by token type for Markdown's own types: headings, emphasis, strong, deleted text and entities. No byte differed from chroma. A fenced block goes to hueview's own lexer for its language where there is one, so Go's departures show in a block marked go. Front matter whose lines end in a lone `\r` departs: hueview lexes it as YAML, as tree-sitter's Markdown grammar reads it, where chroma looks for front matter before it turns `\r` into `\n` and finds none.

Chroma misses many fences, and hueview follows it. A fence counts only when nothing or one word of letters, digits and underscores follows its three backticks, so ` ```rust,ignore `, ` ```css interactive-example ` and ` ```c++ ` are not fences. The stray backticks then pair with later ones as inline code, and prose between them takes the colour of code. Chroma v3.1.1 does the same.

XML's lexer was checked on 2026-12-17 over 81,691 files, 264 MB, 73,674 of them SVG, by group. No byte differed from chroma.
