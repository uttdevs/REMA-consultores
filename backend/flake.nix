{
  description = "DevShell for REMA Backend (Go)";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    utils.url = "github:numtide/flake-utils";
  };

  outputs = { self, nixpkgs, utils }:
    utils.lib.eachDefaultSystem (system:
      let
        pkgs = import nixpkgs { inherit system; };
        gotools = with pkgs; [
          go
          gopls
          go-tools
          delve
          mariadb
        ];
      in {
        devShell = pkgs.mkShell {
          packages = gotools;
          shellHook = ''
            echo "=== MariaDB local para desarrollo ==="
            echo "Inicializar (solo la primera vez):"
            echo "  mariadb-install-db --auth-root-authentication-method=normal --datadir=$PWD/.mariadb-data"
            echo "Arrancar el servidor (en este shell):"
            echo "  mariadbd --datadir=$PWD/.mariadb-data --socket=$PWD/mysqld.sock --port=3306"
            echo "Conectarse al servidor (en otro shell):"
            echo "  mariadb --socket=$PWD/mysqld.sock -e 'CREATE DATABASE IF NOT EXISTS rema_consultores;'"
            echo "Recuerda configurar las variables de entorno de conexión en .env"
          '';
        };
      }
    );
}
