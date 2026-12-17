# huvu

`huvu` colours source files in the terminal, or times hueview against chroma on one. Without FILE it reads stdin; run with neither a FILE nor anything piped in, it prints the usage and exits with E22.

## Language

`--lang` names the language. Without it, the file's name picks it, then a `#!` line, then chroma's guess from the source, else the source is plain text.

## Colours

Colours are 24-bit where `COLORTERM` says the terminal takes them, else 256. `--style` names one of chroma's 74 styles. Without it, huvu asks the terminal for its background colour and takes monokailight when it is light, else monokai. A terminal that does not answer gets monokai.

On a terminal, huvu also paints the style's background under every line, to the right edge. Piped output keeps the text colours only, so `less -R` and other readers get no codes they cannot show.

## Line numbers

`--numbers` puts each line's number in a margin, in the colour chroma gives the style's line numbers. Tabs then become spaces, so indentation keeps its stops.

## Timing

`--time` prints keyval: the time hueview and chroma each take a line, and how many times faster hueview is. `own no` means hueview has no lexer of its own for the language, so both times are chroma's.
