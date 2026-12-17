# Testing

`go test ./...` runs the tests of the library and of `huvu`. `huvu`'s check of its help against docopt needs uv and skips without it. `HUEVIEW_LEXCHECK=DIR go test -run TestOwnLexersMatchChroma -v .` compares the type of every byte's token with chroma's over the files under DIR, and lists the types that differ with an example of each. Its chroma side, and that of `TestOwnLexersSamples`, `TestBenchSamples` and the fuzz targets, is chroma with the rules hueview departs on rewritten as hueview reads them, in `departures_test.go`. C#'s are in `csdepartures_test.go`, with a pass over the tokens for what depends on the code around. `TestListedDepartures` holds an example of each and fails once chroma lexes one as hueview does. Go's departures are no rules of chroma's, so the comparison counts them apart, and `TestGoDepartures` holds an example of each. `TestBrokenCode` cuts a line, a bracket or a closing quote out of the samples in `testdata/broken`, every possible cut in turn, and checks that the colours above the cut hold and how many lines below it change. `HUEVIEW_BROKEN=DIR go test -run TestBrokenCorpus -v .` reports the same for the files under DIR. The fuzz targets in `lex_fuzz_test.go` run with `go test -fuzz`.

## Benchmark

`BenchmarkLex` times hueview and chroma from a source to its tokens, on one file per language in `testdata/bench`. `TestBenchSamples` checks that every lexer has a file there and that both sides give the same tokens. benchstat, Go's tool for comparing benchmark runs, sets the two side by side:

```
go test -run '^$' -bench Lex -count 6 . > new.txt
go run golang.org/x/perf/cmd/benchstat@latest -col /lexer new.txt
```

To see what a change does to the speed, run it on the commit before and the commit after, one right after the other on a quiet machine, and compare the two files:

```
go test -run '^$' -bench 'Lex/.*/lexer=hueview' -count 6 . > old.txt
go run golang.org/x/perf/cmd/benchstat@latest old.txt new.txt
```

Timings from different machines or days do not compare, so the repository keeps no history of them. When a lexer's speed changes, measure the table in [Languages and speed](speed.md) again.

The files keep the licences of their projects, which `testdata/bench/LICENSES` holds. `SOURCES` names each file's repository, tag, commit and path.
