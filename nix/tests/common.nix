{ pkgs }:
{
  mkOfflineSite =
    {
      siteModule,
      diskSize ? 6144,
      memorySize ? 2048,
      cores ? 2,
      writableStore ? true,
      healthTimeout ? null,
    }:
    {
      imports = [ siteModule ];

      # QEMU VM tests boot via direct kernel/initrd without a GRUB boot disk.
      boot.loader.grub.enable = pkgs.lib.mkForce false;

      virtualisation = {
        vlans = [ ];
        qemu.networkingOptions = pkgs.lib.mkForce [ "-nic none" ];
        inherit memorySize cores diskSize;
      }
      // pkgs.lib.optionalAttrs writableStore {
        writableStore = true;
        writableStoreUseTmpfs = false;
      };

      environment.systemPackages = with pkgs; [
        curl
        jq
      ];
    }
    // pkgs.lib.optionalAttrs (healthTimeout != null) {
      miro.agent.healthTimeout = pkgs.lib.mkForce healthTimeout;
    };

  mkHub =
    {
      miroPackages,
      additionalPaths,
      diskSize ? 6144,
      memorySize ? 1024,
      cores ? 2,
    }:
    {
      virtualisation = {
        inherit
          memorySize
          cores
          diskSize
          additionalPaths
          ;
        writableStore = true;
        writableStoreUseTmpfs = false;
      };

      nix.settings = {
        experimental-features = [
          "nix-command"
          "flakes"
        ];
      };

      environment.systemPackages = [
        miroPackages.miro
        pkgs.curl
        pkgs.jq
      ];
    };
}
