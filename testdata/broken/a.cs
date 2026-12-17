using System;

namespace N {
    public class A : B {
        private string s = "one";
        [Obsolete]
        public int F(int[] a, char c) {
            if (a[0] > 1) { return G("two", 'c'); }
            return 0x1F; // c
        }
        const int M = 1;
    }
}
