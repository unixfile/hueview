import os

class A(B):
    """Doc
    string."""
    def f(self, n=1):
        x = {"a": [1, 2], 'b': f"{n!r}"}
        return os.path.join(x["a"], "b")  # c

def g():
    return "end"

n = 1
