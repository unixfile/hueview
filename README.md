# hueview

hueview lexes source code into chroma's tokens for 25 languages, at 0.1 to 2.5 µs a line where chroma takes 2 to 140. Other languages go through chroma. It is for Go programs that highlight whole files at once, eg a server that renders code pages or a static site build.

Its lexers started in [dirview](https://github.com/unixfile/dirview), which colours a code page within 5 ms. It is MIT licensed; the lexers follow chroma's rules, which follow Pygments, so `NOTICE` carries both notices.

## Install

```
go get github.com/unixfile/hueview
```

It needs Go 1.26 and no C compiler. Its one dependency is [chroma](https://github.com/alecthomas/chroma).

The command `huvu` installs with:

```
go install github.com/unixfile/hueview/cmd/huvu@latest
```

## Usage

`Tokens` lexes with hueview's lexer for a chroma lexer, or with chroma's where hueview has none:

```go
toks := hueview.Tokens(lexers.Get("python"), src)
```

`Lexer` wraps a chroma lexer, so it fits wherever chroma takes one, eg its HTML formatter:

```go
it, err := hueview.Lexer(lexers.Get("python")).Tokenise(nil, src)
if err != nil {
	return err
}
return html.New().Format(w, styles.Get("github"), it)
```

`Spans` gives the own lexer's tokens as offsets into the source, so a program that writes its own HTML makes no token strings. It reports false for a language without an own lexer; `Tokens` then gives chroma's:

```go
src, spans, ok := hueview.Spans(lexers.Get("python"), code)
if !ok {
	return writeTokens(hueview.Tokens(lexers.Get("python"), code))
}
for _, sp := range spans {
	write(sp.Type, src[sp.Start:sp.End])
}
```

### huvu

`huvu` colours source files in the terminal, or times hueview against chroma on one. Without FILE it reads stdin; run with neither a FILE nor anything piped in, it prints the usage and exits with E22:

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

```
huvu main.go
huvu --numbers *.go | less -R
huvu --time main.go
git show HEAD:main.go | huvu --lang=go
```

`--time` prints keyval, eg for one of hueview's own files:

```
chroma_us_line 41.27
hueview_us_line 0.43
lang Go
lines 161
own yes
speedup 94.9
```

`--numbers` puts each line's number in a margin, in the colour chroma gives the style's line numbers; tabs then become spaces, so indentation keeps its stops. `own no` means hueview has no lexer of its own for the language, so both times are chroma's. Colours are 24-bit where `COLORTERM` says the terminal takes them, else 256, in chroma's monokai style unless `--style` names another of chroma's 74. Without `--style`, huvu asks the terminal for its background colour and takes monokailight when it is light; a terminal that does not answer gets monokai. On a terminal, huvu also paints the style's background under every line, to the right edge; piped output keeps the text colours only, so `less -R` and other readers get no codes they cannot show.

## Docs

- [Languages and speed](doc/speed.md): the 25 languages, their speed against chroma, and how closely they match it
- [Testing](doc/testing.md): the tests, the comparison with chroma and the fuzz targets
