# Languages and speed

Lexing time in µs a line:

| Language | hueview | chroma |
|---|---|---|
| Go | 0.6 | 35 |
| Python | 0.4 | 63 |
| JavaScript | 0.4 | 22 |
| TypeScript | 0.5 | 24 |
| Shell | 0.5 | 28 |
| C | 0.5 | 44 |
| C++ | 0.6 | 58 |
| JSON | 0.2 | 14 |
| Rust | 0.4 | 48 |
| Java | 0.5 | 28 |
| CSS | 0.5 | 49 |
| YAML | 0.3 | 10 |
| Ruby | 0.9 | 86 |
| PHP | 0.4 | 18 |
| C# | 0.3 | 20 |
| Kotlin | 1.2 | 31 |
| Nix | 2.0 | 60 |
| TOML | 0.2 | 8 |
| Make | 1.0 | 33 |
| Dockerfile | 1.0 | 37 |
| Lua | 0.4 | 23 |
| MySQL | 1.0 | 39 |
| HTML | 0.4 | 18 |
| Markdown | 0.6 | 123 |
| XML | 0.2 | 3 |

These are medians of five runs of `BenchmarkLex` on 2026-12-17, on a laptop's Core i7-10510U, with chroma v2.27.0 and Go 1.27.1. Each language is timed on one file from a public project, 226 to 1,201 lines long; `testdata/bench` holds the files, and its `SOURCES` names where each is from. The time a line depends on the file, so compare the columns rather than the rows. [Testing](testing.md) says how to run it.

Each lexer but Go's follows chroma's rule file for its language, quirks included, except for the departures below; Go's uses the standard library's scanner and types its tokens as chroma does. A check on 2026-12-17 compared the token type of every byte with chroma's over 33,638 files, 136 MB, in the 24 languages but Go. Only Go blocks in four Markdown files differed, outside the departures below; each holds broken code. The corpus came from one machine's system files and package caches, so some languages are thin: 33 Rust files, 32 Java, seven Nix and one Kotlin. C# has had a check of its own since; see below. An earlier check in dirview, on 2026-12-09, covered 466 MB but compared only about 20 groups of types. It missed that the Python and JavaScript lexers gave a plain string type where chroma names the quote, and that Python's gave `self`, exceptions and `%s` the types of other names and text.

Go's lexer was checked the same day over 27,313 files, 384 MB, Go's own source tree among them. It differed only on 4,974 bytes in these departures, where tree-sitter's Go grammar shows chroma wrong:

- A number that chroma's rules split lexes as one. Chroma has no rule for the prefixes `0o` and `0B`, hexadecimal floats like `0x1p-2`, floats with underscores or with nothing between the point and the exponent, like `1_000.5` and `1.e3`, octals like `0_7`, and imaginary numbers like `0x3i` and `1.5e3i`.
- A function whose name starts with a letter outside ASCII lexes as a function; chroma gives it the type of any other name.
- A comment runs to its `*/`. Chroma also ends it at a `*`, a backslash and a line break before a `/`.

Broken Go differs too, as in Go itself: a string without its closing quote ends with its line, where chroma runs on to the next quote in the file, and a raw string without its closing backquote takes the rest of the file, where chroma marks the backquote as an error and goes on.

Chroma lexes a raw string as a Go template, and hueview follows it, quirks included: `1` in `{{1}}` is a name, and only `-1` is a number.

Markdown's lexer was checked on 2026-12-16 over 2,876 files, 35 MB, by group for fenced code and by token type for Markdown's own types: headings, emphasis, strong, deleted text and entities. No byte differed from chroma. A fenced block goes to hueview's own lexer for its language where there is one, so Go's departures show in a block marked go. Front matter whose lines end in a lone `\r` departs: hueview lexes it as YAML, as tree-sitter's Markdown grammar reads it, where chroma looks for front matter before it turns `\r` into `\n` and finds none.

A fence departs too. Chroma v2.27.0 takes a fence only when nothing or one word of letters, digits and underscores follows its three backticks, so ` ```rust,ignore `, ` ```css interactive-example ` and ` ```c++ ` are not fences to it. Their backticks then pair with later ones as inline code, and the prose between comes out as code. hueview takes any info string without a backtick, as tree-sitter's Markdown grammar does, and names the block's lexer by the letters, digits and `#+.-` at its start. Chroma merged the same rule on 2026-12-17, after v3.1.1. Indented fences, fences of tildes and fences longer than three backticks still follow chroma.

A byte order mark at the start of a file is plain text in every language, and the lexer reads the file as if it started after the mark. Chroma has no rule for the mark. In most languages it makes the mark an error, in YAML and PHP the mark joins the first word, and a rule that needs the start of the file or of a line misses, eg a `#!` line in a shell script or a heading in Markdown. Many C# files start with a mark, and Roslyn accepts it. A mark anywhere else lexes as in chroma. On 2026-12-17 no byte differed from chroma, with this departure, over 3,720 C# files that start with a mark, 126 MB, and over the benchmark's file for each language with a mark put before it.

XML's lexer was checked on 2026-12-17 over 81,691 files, 264 MB, 73,674 of them SVG, by group. No byte differed from chroma. One departure came after: chroma ends a DOCTYPE at its first `>`, which with an internal subset, eg `<!DOCTYPE r [ <!ENTITY e "x"> ]>`, lies inside the subset. hueview lexes a document's first DOCTYPE whose subset closes as one declaration to its `]>`, with the subset's comments as comments, as tree-sitter's XML grammar reads it.

## C#

C#'s lexer departs the most, because chroma's rules predate much of the language. Each departure follows Roslyn, the C# compiler's own parser. A check on 2026-12-17 set hueview against it over 6,076 files, 109 MB without blanks: the sources of Jellyfin, Newtonsoft.Json and Roslyn, and Roslyn's tests. The two agree on where every string, character and number starts and ends, but for the code in an interpolated string's holes. Over the 6,062 files of at most 1 MB, no byte differs from chroma with these rules changed:

- Strings. Raw strings, `"""a "b" c"""`, lex as strings in every form, with any number of quotes and dollars, on one line or over several. An interpolated string runs to its own closing quote, past `\"` and past the strings in its holes, as in `$"{d["a"]}"`; `@$"` opens one as `$@"` does. The suffix `u8` belongs to its string. An interpolated string is one token, the code in its holes included, as in chroma.
- Characters written with more than one digit, eg `'\u0041'`.
- Numbers. The suffixes `m`, `u` and `UL`, binary numbers, underscores in hexadecimal and fractions, and `.5` lex as one number, and the dots in `1..5` and `1.ToString()` belong to no number.
- Attributes. A line that starts with `[` holds an attribute only where one can stand and a declaration, a lambda or another attribute follows, or it names a target like `assembly:`. A list or an index there lexes as code. An attribute runs to its own `]`, past any inside it, and more may follow on its line. Chroma colours none of the attributes inside a line, eg `F([A] int x)`, and hueview follows it.
- Declarations. `var` after `using` is a type and no namespace, the name after `using static` is a namespace, and the `struct` or `class` after `record` is a keyword and no name. A `where` after the constraint `class` or `struct` is a keyword too.
- Words that are keywords in some places only: `get`, `set`, `init`, `add`, `remove`, `value`, `alias`, `record`, `partial`, `async`, `await`, `yield` and the words of queries, eg `from`, `group` and `select`. Elsewhere they are names, eg `var value = group.Key`. `value` is a keyword in a setter's body. `thenby` is no word of C#, so it is always a name.

What still differs from Roslyn is mostly the names of types, which chroma leaves plain.

## Broken code

A string without its closing quote ends at its line in Java, JavaScript, TypeScript, JSON, TOML, Lua and CSS, whose strings cannot hold a line break. Chroma runs it on to the next quote, so strings and code swap colours, often to the end of the file. A backslash before the line end continues the string where the language allows it: in JavaScript, TypeScript, JSON, CSS and Lua. In JSON an open value that took its line's comma ends its pair, and in CSS an open string that took its line's `;` ends its declaration, so the next line lexes as it would without the error. The other languages allow line breaks in strings and keep chroma's rules.

Two departures keep valid code right with that change. TOML's `"""` and `'''` strings run to their closing quotes, where chroma reads an empty string and then one that runs on to the next quote. A Java text block may have blanks after its opening quotes, as Java allows.
