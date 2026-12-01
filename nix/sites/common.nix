{ lib, ... }:
{
  imports = [
    ../modules/agent.nix
    ../modules/inference.nix
  ];

  networking = {
    useDHCP = false;
    interfaces = { };
    nameservers = [ ];
  };

  services.timesyncd.enable = false;

  miro.agent = {
    enable = true;
    # Dev-only keys (insecure; see keys/dev/README.md).
    trustedNixPublicKeys = [
      (lib.strings.trim (builtins.readFile ../../keys/dev/nix-cache.pub))
    ];
    hubPublicKeyFile = ../../keys/dev/hub.pub;
  };

  miro.inference.enable = true;

  system.stateVersion = "25.05";
}
