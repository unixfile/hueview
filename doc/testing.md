# Testing

`go test .` runs the tests. `HUEVIEW_LEXCHECK=DIR go test -run TestOwnLexersMatchChroma -v .` compares every lexer with chroma over the files under DIR. The fuzz targets in `lex_fuzz_test.go` run with `go test -fuzz`.
