package p;

import java.util.List;

/** Doc. */
public class A extends B {
    private String s = "one";

    @Override
    public int f(int[] a, char c) {
        if (a[0] > 1) { return g("two", 'c'); }
        return 0x1F; // c
    }

    static final int N = 1;
}
