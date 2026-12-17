#include <stdio.h>
#define N 10

/* two
   lines */
static int f(int a, char *s) {
	char b[N] = "one";
	if (a > 0) { printf("%d\n", a); }
	return s[0] == 'c' ? 1 : 0x1F;
}

int main(void) {
	return f(1, "end"); // c
}
