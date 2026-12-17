import { a } from 'b';

function f(x, y) {
  const s = "one" + 'two';
  let t = `t${x + 1}u`;
  if (x[0] > 1) { return /a[/]b/g; }
  return g("three", { k: 2 }); // c
}

class A extends B {
  get() { return null; }
}
var n = 1;
