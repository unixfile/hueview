package p

import a.b

/* c */
class A(val n: Int) : B() {
    val s = "one"
    fun f(a: List<Int>, c: Char): Int {
        if (a[0] > 1) { return g("two $n", 'c') }
        return 0x1F // c
    }
}

val end = 1
