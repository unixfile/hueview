# hueview

hueview is a fast syntax highlighter: a command, `huvu`, and a Go library. It takes 0.2 to 2 µs a line in 25 languages, where [chroma](https://github.com/alecthomas/chroma) takes 3 to 123, and gives the same colours but for a few [listed differences](doc/speed.md). Other languages go through chroma. `huvu --time` shows the difference on a file of your own, here one of hueview's:

```
$ huvu --time jslex.go
chroma_us_line 54.07
hueview_us_line 0.41
lang Go
lines 428
own yes
speedup 132.6
```

The library is for Go programs that highlight whole files at once, eg a server that renders code pages or a static site build. The lexers started in [dirview](https://github.com/unixfile/dirview), which colours a code page within 5 ms.

## Install

hueview needs Go 1.26 and no C compiler. The command:

```
go install github.com/unixfile/hueview/cmd/huvu@latest
```

The library, whose one dependency is chroma:

```
go get github.com/unixfile/hueview
```

## Usage

`huvu` colours files, or stdin, in the terminal:

```
huvu main.go
huvu --numbers *.go | less -R
git show HEAD:main.go | huvu --lang=go
```

```
Usage:
  huvu [--lang=LANG] [--style=NAME] [--numbers] [--] [FILE...]
  huvu (-t | --time) [--lang=LANG] [--] [FILE]
  huvu -h | --help
  huvu -V | --version

Without FILE, huvu reads the source on stdin. With more than one FILE,
a line ==> FILE <== comes before each. Colours are 24-bit when
COLORTERM is truecolor or 24bit, else 256.

Options:
  --lang=LANG    the language: a name, alias or file name chroma knows, eg
                 go, python or main.go; without it, the file's name picks
                 it, then a #! line, then chroma's guess from the source,
                 else plain text
  --style=NAME   the colour scheme, one of chroma's styles, eg github-dark,
                 dracula or solarized-light; without it, monokai, or
                 monokailight on a terminal whose background is light
  --numbers      number the lines
  -t, --time     lex the source with hueview and with chroma and print as
                 keyval the time each takes a line
  -h, --help     print this help
  -V, --version  print where and from which commit huvu was built
```

### As a library

`Lexer` puts hueview's lexer behind a chroma lexer, so a program that uses chroma keeps its styles and formatters:

```go
it, err := hueview.Lexer(lexers.Get("python")).Tokenise(nil, src)
if err != nil {
	return err
}
return html.New().Format(w, styles.Get("github"), it)
```

A language hueview has no lexer for keeps chroma's. `Tokens` and `Spans` give the tokens without a formatter; see [the library](doc/library.md).

## Docs

- [huvu](doc/huvu.md): how it picks the language, the colours and the background, and what `--time` prints
- [The library](doc/library.md): `Lexer`, `Tokens` and `Spans`
- [Languages and speed](doc/speed.md): the 25 languages, their speed against chroma, and how closely they match it
- [Testing](doc/testing.md): the tests, the comparison with chroma, the fuzz targets and the benchmark

hueview is MIT licensed. Its lexers follow chroma's rules, which follow Pygments', so `NOTICE` carries both notices.
