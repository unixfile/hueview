package hueview

import (
	"go/scanner"
	"go/token"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// hueview's lexers keep every byte of the source, in order, and
// never panic, whatever the source. Run each with go test -fuzz, eg
// go test -run '^$' -fuzz '^FuzzShTokens$' -fuzztime 60s .
func fuzzLexer(f *testing.F, lex func(string) []chroma.Token, seeds ...string) {
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		code := ensureLF(src)
		var text strings.Builder
		for _, tok := range lex(code) {
			if tok.Value == "" {
				t.Fatalf("an empty token of type %v", tok.Type)
			}
			text.WriteString(tok.Value)
		}
		if text.String() != code {
			t.Fatalf("text not preserved:\n got %q\nwant %q", text.String(), code)
		}
	})
}

func FuzzGoTokens(f *testing.F) {
	fuzzLexer(f, goTokens, "package main\n\nfunc main() {\n\tx := `raw\nstring` + \"s\\\"\" // c\n\t/* b */ _ = 'r' + 0x1p-2i\n}\n", "`", "/*", "'\\", "\"\\", "0x_", "\xff\xfe", "x := []int{1, 2}[0:1:2]")
}

func FuzzPyTokens(f *testing.F) {
	fuzzLexer(f, pyTokens, "def f(x: int = 1) -> str:\n    '''doc'''\n    return f\"{x!r:>{w}}\" + r'\\d' # c\n", "f'{", "'''", "\"\"\"", "rb'", "@dec\nclass A(B):\n\tpass\n", "x = 1_000.5e-3j", "lambda: (yield)", "\\\n", "f'{x:{y:{z}}}'", "\xff")
}

func FuzzShTokens(f *testing.F) {
	fuzzLexer(f, shTokens, "#!/bin/sh\nset -eu\nx=${1:-$(pwd)}\ncat <<'EOF' >\"$x\"\nbody $y\nEOF\ncase $x in a|b) echo \"$((1+2))\" ;; esac\n", "$(", "${", "<<", "<<-EOF\n\tx\n\tEOF\n", "'", "\"$(\"", "$'\\x'", "`", "\\", "a=(1 2)", "\xff")
}

func FuzzJsTokens(f *testing.F) {
	fuzzLexer(f, jsTokens, "const f = (a, b) => a / b / 2; // c\nlet r = /a[/]b/gi.test(`x ${y + `z${w}`} q`);\n/* c */ class A extends B { #p = 1n; }\n", "`${", "/", "/[", "'\\", "0x", "a?.b ?? c", "x\n/re/", "\xff")
}

func FuzzCTokens(f *testing.F) {
	fuzzLexer(f, cTokens, "#include <stdio.h>\nstatic int f(void) {\n\treturn x ? y : 0x1FUL + 1.5e3f + L'a' + '\\012';\n}\n", "#if 0\n#if x\n#endif\n#else\n", "  /* c */ #define X \\\n  1\n", "int f(a)\nint a;\n{", "\"\\", "/*", "//\\\n", "'", "x:\n", "\xff")
}

// fuzzChroma checks an own lexer against chroma's on any source: every
// byte gets the type chroma gives it. Run each with go test -fuzz, eg
// go test -run '^$' -fuzz '^FuzzCChroma$' -fuzztime 60s .
func fuzzChroma(f *testing.F, name string, seeds ...string) {
	fuzzChromaExcept(f, name, nil, seeds...)
}

// fuzzChromaExcept is fuzzChroma that skips each source skip accepts.
func fuzzChromaExcept(f *testing.F, name string, skip func(string) bool, seeds ...string) {
	lexer := codeLexer(name)
	for _, s := range seeds {
		f.Add(s)
		f.Add(byteOrderMark + s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if !utf8.ValidString(src) || skip != nil && skip(src) {
			return
		}
		start := time.Now()
		it, err := chroma.Coalesce(refLexer(lexer)).Tokenise(nil, src)
		if err != nil {
			return
		}
		toks := it.Tokens()
		// Chroma gives each rule's regular expression 250 ms, after
		// which the rule fails to match and a later one takes the text,
		// eg a heredoc with a delimiter 2,000 characters long lexes as
		// plain text. Where chroma ran that long, its answer depends on
		// the machine's speed, so the input proves nothing.
		if time.Since(start) > 200*time.Millisecond {
			return
		}
		code := ensureLF(src)
		if d := diffChroma(lexer, code, toks); d != "" {
			t.Fatalf("%q%s", code, d)
		}
	})
}

// Go's lexer is the standard library's scanner, which parts from chroma's
// rules on broken code, so only a source the scanner takes is compared.
func FuzzGoChroma(f *testing.F) {
	fuzzChromaExcept(f, "a.go", goOddSource, "//go:build x\n\npackage p\n\nimport \"fmt\"\n\ntype T[K any] struct{ a map[string]chan int }\n\nfunc (t *T[K]) F(a ...int) (n int) {\n\tn &^= 1 &^ 2\n\tn ^= 3\n\tfmt.Println (len(a), `raw`, 'r', nil, <-ch) // c\n\t/* m */\n}\n", "0o7 + 0x1p-2 + 0B1 + 1_0.5e3i + 0_7 + 1.e3", "Φx(1)", "\ufeffpackage p", "`{{- if (eq .A $b) | len \"q\" 'c' -1.5e+3i -}}{{/* c */}}{{end}}`", "`{{- /* a */ /* b */ -}}`", "`{{( }}`", "`{{0x1F -017 0b1 .5 $ $x := 1}}`", "x\n(y)", "a /* b */ (c)")
}

// FuzzGoTemplateChroma puts its source between backquotes, as the template
// of a raw string.
func FuzzGoTemplateChroma(f *testing.F) {
	for _, s := range []string{"{{- if (eq .A $b) | len \"q\" 'c' -1.5e+3i -}}{{/* c */}}{{end}}", "{{0x1F -017 0b1 .5 $ $x := 1}}", "{{- /* a */ /* b */ -}}", "{{( }} )}}", "{{'\\x41' '\\777' '\\u00e9' ''' \"\\\""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		code := "`" + ensureLF(src) + "`"
		if !utf8.ValidString(src) || strings.Contains(src, "`") || goOddSource(code) {
			return
		}
		start := time.Now()
		it, err := chroma.Coalesce(lexers.Go).Tokenise(nil, code)
		if err != nil {
			return
		}
		toks := it.Tokens()
		if time.Since(start) > 200*time.Millisecond {
			return
		}
		if d := diffChroma(lexers.Go, code, toks); d != "" {
			t.Fatalf("%q%s", code, d)
		}
	})
}

// goOddSource reports whether the comparison with chroma leaves src out:
// Go's scanner finds an error in it, a word or number touches the end of a
// number, where chroma splits 0x1p+2x its own way, or chroma ends a comment
// too soon, at a *, a backslash and a line break before a /.
func goOddSource(src string) bool {
	src = ensureLF(src)
	var s scanner.Scanner
	errs := 0
	file := token.NewFileSet().AddFile("", -1, len(src))
	s.Init(file, []byte(src), func(token.Position, string) { errs++ }, scanner.ScanComments)
	numberEnd := -1
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF || errs > 0 {
			return errs > 0
		}
		number := tok == token.INT || tok == token.FLOAT || tok == token.IMAG
		if file.Offset(pos) == numberEnd && (number || tok == token.IDENT || tok.IsKeyword()) {
			return true
		}
		if number {
			numberEnd = file.Offset(pos) + len(lit)
		}
		if tok == token.COMMENT && strings.Contains(lit, "*\\\n/") {
			return true
		}
	}
}

func FuzzCChroma(f *testing.F) {
	fuzzChroma(f, "a.c", "#include <stdio.h>\nstatic int f(void) {\n\treturn x ? y : 0x1FUL + 1.5e3f + L'a' + '\\012';\n}\n", "#if 0\n#if x\n#endif\n#else\n", "  /* c */ #define X \\\n  1\n", "int f(a)\nint a;\n{", "\"\\", "/*", "//\\\n", "'", "x:\n", "a\u200d:", "int f\u200c(x) {")
}

func FuzzCppChroma(f *testing.F) {
	fuzzChroma(f, "a.cpp", "#include <vector>\nnamespace n {\ntemplate <class T> struct [[nodiscard]] A : B {\n  enum class E { a };\n  int f() const noexcept { return 0x1'F + 0b1'0 + 0'7 + u8\"x\" + L'a'; }\n};\n}\n", "R\"x{,16}(a)x{,16}\"", "R\"(a)\"", "class\n{", "struct *p;", "a ? b : c;", "std::cout << 1;", "#if 0\nx\n#endif\n", "'", "\"\\", "a‍:")
}

func FuzzCppTokens(f *testing.F) {
	fuzzLexer(f, cppTokens, "namespace n { class A { int f() { return 1; } }; }\n", "R\"x{,16}(", "[[", "0x'", "enum class", "\xff")
}

func FuzzTSChroma(f *testing.F) {
	fuzzChroma(f, "a.ts", "import { a } from 'b';\nexport function f<T>(x: T): Array<string> {\n  const r = /a[/]b/g, n = 0x1F + 1.5e3;\n  return `t${x}\\n` + \"q\\\"\" ? a : b;\n}\n", "<div className=\"x\" onClick={() => f()}>hi</div>", "a<b && c>d", "<!-- c -->", "module \"m\" {", "f() {", "/re/u", "'\\", "\"", "@dec class A {}")
}

func FuzzTSTokens(f *testing.F) {
	fuzzLexer(f, tsTokens, "let x: number = 1;\n", "`${", "<a b={", "/[", "<!--", "\xff")
}

func FuzzJSONChroma(f *testing.F) {
	fuzzChroma(f, "a.json", "{\"a\": [1, -2.5e3, true, null, \"x\\\"y\"], // c\n \"b\": {}}\n", "[1, 2", "{1: 2}", "\"\\", "0123", "-", "// c", "{\"a\":1}}", "{\"\"\"\\\n\"")
}

func FuzzJSONTokens(f *testing.F) {
	fuzzLexer(f, jsonTokens, "{\"a\": [1, 2]}", "\"", "{", "\xff")
}

func FuzzJSChroma(f *testing.F) {
	fuzzChroma(f, "a.js", "const re = /a[/]b/g, n = 0x1F + 1.5e3;\nlet s = `t${a + `n${b}`}u` + \"q\\\"\" + 'x';\n", "x = [\n\t/a/v,\n\n\t/b/,\n];\n", "/[", "`${", "<!--", "a / b / c")
}

func FuzzPyChroma(f *testing.F) {
	fuzzChroma(f, "a.py", "def f(x: int = 1) -> str:\n    '''doc'''\n    return f\"{x!r:>{w}}\" + r'\\d' # c\n", "f'{", "'''", "@dec\nclass A(B):\n\tpass\n", "x = 1_000.5e-3j", "\\\n", "if\u200d self\u0301 def f\u200c(None\u200d): f'{not\u0301}'\n")
}

func FuzzShChroma(f *testing.F) {
	fuzzChroma(f, "a.sh", "#!/bin/sh\nset -eu\nx=${1:-$(pwd)}\ncat <<'EOF' >\"$x\"\nbody $y\nEOF\ncase $x in a|b) echo \"$((1+2))\" ;; esac\n", "$(", "${", "<<-EOF\n\tx\n\tEOF\n", "$'\\x'", "a=(1 2)")
}

func FuzzRustChroma(f *testing.F) {
	fuzzChroma(f, "a.rs", "#![allow(x)]\n/// doc\nfn main() -> Result<(), Box<dyn Error>> {\n    let x: &'a mut u8 = 1.5e3f32 as _;\n    println!(\"{} {{}}\", r#\"raw\"#, b'\\x80', '\\u{1F600}');\n    'outer: loop { break 'outer; }\n}\n", "1.2.3", "0..=10", "MAX_VALUE", "/** d */", "/* a /* b */ c */", "$x $( $)", "\"\\", "'", "#!/usr/bin/env rust\n")
}

func FuzzRustTokens(f *testing.F) {
	fuzzLexer(f, rustTokens, "fn f() {}\n", "r#\"", "/*", "format!(\"{", "b'", "\xff")
}

func FuzzJavaChroma(f *testing.F) {
	fuzzChroma(f, "a.java", "package a.b;\nimport static java.util.*;\n@Override\npublic static <T> List<T> f(int x) throws E {\n  var y = 0x1.8p1 + 1e5f + 12e5 + 0_7L + .5 + 'c' + '\\u0041';\n  String s = \"\"\"\n  text\"\"\";\n  label: for (;;) { break label; }\n}\n", "public record R(int x) {}", "non-sealed class A", "\n\ndefault:", "'", "\"\\", "/* x", "a b\nc(")
}

func FuzzJavaTokens(f *testing.F) {
	fuzzLexer(f, javaTokens, "class A { void f() {} }\n", "\"\"\"\n", "'\\u", "0x.", "\xff")
}

func FuzzCSSChroma(f *testing.F) {
	fuzzChroma(f, "a.css", "@media (max-width: 10px) {\n  a.b#c::before, div > p:hover { color: #fff; margin: -1.5em 0 !important; background: url(\"x.png\") no-repeat; --x-y: calc(1px + 2%); }\n}\n@import 'a.css';\n", "a{\n@b c\n}", "a{b:c}", "/* x", "\"\\", "a { width: rgba(0,0,0,.5) }", "a{b:url(x}")
}

func FuzzCSSTokens(f *testing.F) {
	fuzzLexer(f, cssTokens, "a { b: c; }\n", "@a{", "a{b:", "url(", "\xff")
}

func FuzzYAMLChroma(f *testing.F) {
	fuzzChroma(f, "a.yaml", "---\n# c\nkey: value # c\n\"q k\": 'v'\nlist:\n  - a: 1.5e3\n  - !!str &x *y\n? - z\nblock: |-\n  one\n\n  two\nlast\ndate: 2001-12-14t21:59:43.10 -05:00\nn: -5 0x1f .inf yes\n...\n", "%include  ", "'a\\'", "\"\\\"\\\\\"", "a: \"x\n", "1.5x", "x // y")
}

func FuzzYAMLTokens(f *testing.F) {
	fuzzLexer(f, yamlTokens, "a: b\n", "|\n ", "'\\", "\"", "\xff")
}

func FuzzRubyChroma(f *testing.F) {
	fuzzChroma(f, "a.rb", "#!/usr/bin/env ruby\n# c\nmodule A::B\n  class C < D\n    def self.f(x, *y)\n      @a = \"s #{x + 1} \\n\" + 'q' + %w[a b] + %r{x}i + :sym + ?a\n      return /re#{1}/ if x =~ /a/\n      $stdout.puts <<-EOS\n      0x1f 0b10 07 1_000\n    end\n  end\nend\n__END__\nd\n", "=begin x\n=end\n", "x = % a b ", "%q!a\\!", "a /b", "def <=>(o)", "class << self", "?\\M-a", "defined?(x)", ":\"s#{1}\"", "`ls`", "x.`")
}

func FuzzRubyTokens(f *testing.F) {
	fuzzLexer(f, rubyTokens, "def f; end\n", "%(", "#{", "\"", "/", "<<A\n", "\xff")
}

func FuzzPHPChroma(f *testing.F) {
	fuzzChroma(f, "a.php", "<?php\nnamespace A\\B;\n#[Attr(1)]\nfinal class C extends D {\n  const X = 0x1F;\n  public function __construct(private $a) { $this->a = \"x {$a['k']} ${b} $c[0] \\n\" . 'q\\'' . <<<EOT\n  body\n  EOT;\n  }\n}\n// c\n/** d */ /* m */ # h\n?>\n<p>x</p>\n", "$$a ${'b'}", "function &f()", "new class {}", "\"{${x}}\"", "1.5e3 0o17 017 0b1", "'\\", "\"$a[ b]\"", "İF")
}

func FuzzPHPTokens(f *testing.F) {
	fuzzLexer(f, phpTokens, "<?php echo 1;\n", "<<<A\n", "\"{$", "#[", "?>", "\xff")
}

func FuzzCSChroma(f *testing.F) {
	fuzzChroma(f, "a.cs", "using System.Linq;\nnamespace A.B\n{\n    [Serializable]\n    public sealed class C : D\n    {\n        /// doc\n        public int? X { get; set; } = 0x1F + 1.5e3f + 'c' + '\\n';\n        string s = @\"a\"\"b\" + $\"{x}\" + \"q\\\"\";\n#region r\n        extern alias Y; global::Z z;\n    }\n}\n", "\"abc", "@\"a\"\"", "'''", "using (x)", "/* x",
		"\"\"\"\n a \"\" b\n \"\"\"u8 + $$\"\"\"{a} {{b[\"c\"]:D2}}\"\"\" + \"\"\"a", "$\"a {{ {b:C\\\"} {$\"{c}\"} {d('}', @\"}\")} \\\" \" + @$\"a\"\"{b}\" + $@\"{c:\"\"}\"", "$\"{a /* } */ // }\n}\"", "$\"{'a\nb\" $\"{\"a\nb",
		"0b1_0UL + 0x_FFu + 1_0.5e-1_0m + .5f + 1..2 + 1.A + 3D + '\\u0041' + '\\x4' + '\\U0001F600'",
		"// c\n[assembly: A]\n[A(\"]\", B = new[] { 1 })] [B]\n[C] // d\n#if x [\npublic int F(\n  [D] int a) => x switch {\n  [a, b] => 1 };\nvar a = \"b\n[A]\nint c;\nx =\n  [a, b];\nreturn\n  [A] (x) => x[\n  0];",
		"using var a = b; using static A.B; record struct C(int x); record class D where T : class\n where U : struct where V { record = record.x; }",
		"int A { [A] get; private set => x = F(value, value: value); }\nevent E F { add { a[value] = value; } remove => b(value); }\nvalue = set.add;",
		"var q = from a in b join c in d on a.x equals c.x into e let f = -a where (f) orderby f descending, a ascending group f by a into g select !g; select(a); from.x = group; (A)select(b);",
		"async (a) => await b; await.c; yield return d; yield = e; partial void F(); partial = async; static partial (int, int) G();", "a->get; b::set { ; c..value;")
}

func FuzzCSTokens(f *testing.F) {
	fuzzLexer(f, csTokens, "class A {}\n", "@\"", "$@\"", "'", "\xff")
}

func FuzzKotlinChroma(f *testing.F) {
	fuzzChroma(f, "a.kt", "package a.b\nimport x.y.*\n@Suppress(\"x\")\ndata class C<in T : Any>(val a: Int = 0x1F_FFuL) : D() {\n    companion object { const val X = 1.5e3f }\n    fun <T> `f g`(x: T?): String = \"s $a ${b} \\n\\u0041\" + \"\"\"raw $c \"\" \"\"\" + 'c' + '\\u0041'\n    // c\n    /* m */\n}\n", "Foo.bar", "my_var", "x !in y", "\"\\q", "\"\"\"a\"\"", "fun <int>")
}

func FuzzKotlinTokens(f *testing.F) {
	fuzzLexer(f, ktTokens, "fun f() {}\n", "\"\"\"", "`", "'\\u", "\xff")
}

func FuzzNixChroma(f *testing.F) {
	fuzzChroma(f, "a.nix", "{ pkgs ? import <nixpkgs> {}, lib, ... }:\nlet\n  x = 1.5 + -2 / 3e4;\n  s = \"a ${x} \\n\" + ''\n    b ''${y} '''\n  '';\nin rec {\n  inherit (pkgs) hello;\n  p = ./foo/bar + ~/baz + https://x.org/a?b;\n  f = a: b: if a == b then builtins.map f [ 1 2 ] else throw \"no\";\n  # c\n  /* m */\n}\n", "a - b", "a-b", "x.${y}", "0.5e", "'''", "\"\\")
}

func FuzzNixTokens(f *testing.F) {
	fuzzLexer(f, nixTokens, "{ a = 1; }\n", "''", "${", "/*", "\xff")
}

func FuzzMakeChroma(f *testing.F) {
	fuzzChroma(f, "Makefile", "# c\nCC ?= gcc\nCFLAGS := -O2 \\\n\t-Wall\nexport PATH\nexport X = 1\n.PHONY: all clean\nall: $(OBJ) | dir, x # c\n\t$(CC) -o $@ $^ \"$<\"\n\n%.o: %.c\n\t@echo 'x'\nfoo bar\n", "export  \n  A", "x$(a(b)c)", "a: \\\n b", "\"\\", "'a\\'")
}

func FuzzMakeTokens(f *testing.F) {
	fuzzLexer(f, makeTokens, "all:\n\techo\n", "$(", "export ", "\t", "\xff")
}

func FuzzTOMLChroma(f *testing.F) {
	fuzzChroma(f, "a.toml", "# c\n[package]\nname = \"x\" # c\nversion = '1.0'\n[[bin]]\nn = +1_000\nf = -3.14\nd = 1979-05-27T07:32:00Z\ne = 1979-05-27T07:32:00.9+-07:00\nok = true\narr = [1, 2]\nt = { a = 1 }\n", "1979-05-27", "\"a\\\"", "truex", "+x")
}

func FuzzTOMLTokens(f *testing.F) {
	fuzzLexer(f, tomlTokens, "a = 1\n", "\"", "'", "\xff")
}

func FuzzDockerChroma(f *testing.F) {
	fuzzChroma(f, "Dockerfile", "# c\nFROM golang:1.22 AS build\nARG X=1 Y=2\nENV PATH=/x \\\n    A=b\nRUN apt-get update && \\\n    apt-get install -y x\n\nCOPY . /src\nWORKDIR /src\nHEALTHCHECK --interval=5m \\\n  CMD curl -f http://x/\nCMD [\"./app\", \"-v\"]\nEXPOSE 8080/tcp\nonbuild run x\n", "FROM x/", "FROM \n", "ENVIRONMENT=x", "VOLUME /data", "RUN a \\\n\n", "ſhell [1]")
}

func FuzzDockerTokens(f *testing.F) {
	fuzzLexer(f, dockerTokens, "FROM x\n", "CMD [", "\\\n", "\xff")
}

func FuzzLuaChroma(f *testing.F) {
	fuzzChroma(f, "a.lua", "#!/usr/bin/lua\n-- c\n--[==[ m ]==]\nlocal M = {}\nfunction M.a.b:c(x, ...)\n  local s = 'a\\n\\x41\\u{48}\\z  b' .. \"q\\\"\" .. [[long]]\n  for i = 0x1F, 1.5e3 do goto done end\n  ::done::\n  return not x and #s ~= 0\nend\nreturn M\n", "function a --c\n.b()", "'\\q'", "1..2", "0x.p1", "function 1a()")
}

func FuzzLuaTokens(f *testing.F) {
	fuzzLexer(f, luaTokens, "local x = 1\n", "--[[", "[==[", "'\\", "\xff")
}

func FuzzHTMLChroma(f *testing.F) {
	fuzzChroma(f, "a.html", "<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<!-- c -- x -->\n<style>\nbody { color: red; }\n</style>\n<script src='a.js'></script>\n<script>\nvar x = 1 < 2;\n</script>\n</head>\n<body class=a data-x = \"y\">\n<p>a &amp; b &c</p><br/>\n<![CDATA[ x ]]><?php echo 1 ?>\n</body>\n</html>\n", "<script>x", "<SCRIPT>a()</ſcript >", "<a b=>c</a>", "<scriptx>", "< / a >", "<a \"x\">")
}

func FuzzHTMLTokens(f *testing.F) {
	fuzzLexer(f, htmlTokens, "<p>x</p>\n", "<script>", "<!--", "&", "\xff")
}

func FuzzMySQLChroma(f *testing.F) {
	fuzzChroma(f, "a.sql", "-- c\n# c\n/* a /* b */ c */\nCREATE TABLE `t` (\n  id INT(11) NOT NULL AUTO_INCREMENT,\n  name varchar (255) DEFAULT _utf8'x''y',\n  f DOUBLE PRECISION, nullable BOOL\n) ENGINE=InnoDB CHARSET=utf8;\nSELECT count(*), @v, .5e+3, 1.5 FROM t WHERE a = \"q\" AND b <> 'a\\'b';\n", "1int", "ſet", "Kill", "@a_b", "$x", "é", "_a b'")
}

func FuzzMySQLTokens(f *testing.F) {
	fuzzLexer(f, mysqlTokens, "select 1;\n", "/*", "'", "\xff")
}

// Go's lexer parts from chroma's on broken code, eg a string left open, so
// a fenced block in Go is left out of the comparison; FuzzGoChroma covers
// it. So is front matter that ends its lines with a lone \r, a listed
// departure that TestMarkdownLoneCRFrontMatter covers.
func FuzzMarkdownChroma(f *testing.F) {
	fuzzChromaExcept(f, "a.md", func(src string) bool { return mdFencesGo(src) || mdLoneCRFrontMatter(src) }, "---\ntitle: x\n---\n# Title\n## Sub\n<!-- c -->\n- [x] done *now*\n  * a **b** ~~c~~ `d`\n1. one [l](u) ![i](p)\n> q\ntext\n*e* @who #tag a\\*b\n```\nplain\n```\n```go\nfunc f() {}\n```\n```py\nx = 1\n```\n", "#\nx\n", "\n\n- a\n", "x\n*a* b", " **a**b**.", " ~~a\nb~~ ", "```md\n# x\n```\n", "```sql\n", "[a\nb](c\nd)", "-\u00a0x\n")
}

func FuzzMarkdownTokens(f *testing.F) {
	fuzzLexer(f, mdTokens, "# x\n", "```go\n", "<!--", "---\n", " **", "\xff")
}

// mdFencesGo reports whether a line of src opens a fenced block whose
// language chroma looks up as Go.
func mdFencesGo(src string) bool {
	for _, line := range strings.Split(src, "\n") {
		if rest, ok := strings.CutPrefix(line, "```"); ok {
			rest = strings.TrimLeft(rest, " \t")
			name := rest[:wordEnd(rest, 0, isFenceNameRune)]
			if name != "" && lexers.Get(name) == lexers.Go {
				return true
			}
		}
	}
	return false
}

// mdLoneCRFrontMatter reports whether src has front matter only when a
// lone \r counts as a line end.
func mdLoneCRFrontMatter(src string) bool {
	src = strings.TrimPrefix(src, byteOrderMark)
	return mdFrontMatter(ensureLF(src)) != mdFrontMatter(strings.ReplaceAll(src, "\r\n", "\n"))
}

func FuzzXMLChroma(f *testing.F) {
	fuzzChroma(f, "a.xml", "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE r>\n<!-- c -->\n<r:a xmlns:r='u' b=\"1\" c=2>\n  t &amp; x<![CDATA[ <y> ]]>\n  <e/>\n</r:a>\n", "<a b>", "<a b=>", "<a b=\"c>", "&a b;", "<!--", "<?x", "<![CDATA[", "< / a >", "<a\n/>")
}

func FuzzXMLTokens(f *testing.F) {
	fuzzLexer(f, xmlTokens, "<a b=\"c\"/>\n", "<", "&", "<!--", "\xff")
}
