import { a } from 'b';

export function f<T>(x: T, y: string): number {
  const s: string = "one" + 'two';
  let t = `t${x}u`;
  if (a[0] > 1) { return 2; }
  return g("three", { k: 2 }); // c
}

interface A extends B {
  n: number;
}
let n = 1;
