{ pkgs, lib, ... }:
let
  # c
  a = "one ${pkgs.b}";
  l = [ 1 true ./x ];
  s = ''
    two
  '';
in {
  enable = lib.mkIf (a == "c") false;
  n = { inherit a; };
  end = 1;
}
