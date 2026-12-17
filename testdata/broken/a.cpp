#include <vector>
namespace n {
template <class T> struct A : B {
  int f(T x) const { return v[0] + 'c'; }
  std::string s = "one";
  auto r = R"(raw
text)";
};
}

int main() {
  n::A<int> a;
  return a.f(1) + g("end"); // c
}
