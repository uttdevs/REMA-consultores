# flake.nix
{
    description = "Simple flake for development";

    inputs = {
        nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
        utils.url = "github:numtide/flake-utils";
    };

    outputs = { self, nixpkgs, utils }:
        utils.lib.eachDefaultSystem (
            system:
        let
            pkgs = import nixpkgs { inherit system; };
        tools = with pkgs; [
          nodejs_22
          pnpm
          # playwright-test
        ];
      in {
        devShell = pkgs.mkShell {
          packages = tools;
          shellHook = ''
            export NODE_OPTIONS="--max-old-space-size=4096"
            # echo "Recuerda instalar los navegadores de Playwright con: pnpm exec playwright install"
          '';
        };
      }
    );
}
