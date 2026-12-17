<?php
namespace P;

/** Doc. */
class A extends B {
    private $s = 'one';

    public function f(array $a, $n = 1) {
        if ($a[0] > 1) { return "two $n"; }
        echo $this->s, strlen('three'); // c
        return null;
    }
}
$n = 1;
?>
<p>end</p>
