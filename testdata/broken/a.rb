require 'a'

class A < B
  attr_reader :n
  def f(x, y = 1)
    s = "one #{x[0]} two"
    h = { :a => 'b', c: [1, 2] }
    puts(s) if x =~ /a[b]c/
    h.map { |k, v| k } # c
  end
end

N = 1
