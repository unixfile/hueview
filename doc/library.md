# The library

`Lexer`, `Tokens` and `Spans` each take a chroma lexer, eg `lexers.Get("python")`, and use hueview's lexer for its language where there is one.

`Lexer` wraps the chroma lexer, so it fits wherever chroma takes one, eg its HTML formatter:

```go
it, err := hueview.Lexer(lexers.Get("python")).Tokenise(nil, src)
if err != nil {
	return err
}
return html.New().Format(w, styles.Get("github"), it)
```

`Tokens` returns chroma's tokens, from hueview's lexer or from chroma's where hueview has none:

```go
toks := hueview.Tokens(lexers.Get("python"), src)
```

`Spans` gives hueview's own tokens as offsets into the source, so a program that writes its own HTML makes no token strings. It reports false for a language hueview has no lexer for; `Tokens` then gives chroma's:

```go
src, spans, ok := hueview.Spans(lexers.Get("python"), code)
if !ok {
	return writeTokens(hueview.Tokens(lexers.Get("python"), code))
}
for _, sp := range spans {
	write(sp.Type, src[sp.Start:sp.End])
}
```
