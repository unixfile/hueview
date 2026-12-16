# hueview

hueview lexes source code into chroma's tokens for 23 languages, at 0.1 to 2.5 µs a line where chroma takes 2 to 68. Other languages go through chroma. It is for Go programs that highlight whole files at once, eg a server that renders code pages or a static site build.

Its lexers started in [dirview](https://github.com/unixfile/dirview), which colours a code page within 5 ms. It is MIT licensed; the lexers follow chroma's rules, which follow Pygments, so `NOTICE` carries both notices.

## Install

```
go get github.com/unixfile/hueview
```

It needs Go 1.26 and no C compiler. Its one dependency is [chroma](https://github.com/alecthomas/chroma).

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

## Docs

- [Languages and speed](doc/speed.md): the 23 languages, their speed against chroma, and how closely they match it
- [Testing](doc/testing.md): the tests, the comparison with chroma and the fuzz targets
