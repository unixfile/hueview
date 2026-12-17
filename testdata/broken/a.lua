-- c
local a = require("a")
local s = [[raw
text]]

function a.f(x, y)
  local t = { 1, 2, k = 'one' }
  if x[1] > 0 then return "two" .. t.k end
  for i = 1, #t do print(i, "three") end
  return nil
end

return a
