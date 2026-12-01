{ lib, ... }:
{
  imports = [ ./common.nix ];

  networking.hostName = "site-b";

  environment.etc."miro-release".text = lib.mkDefault "smollm2-360m-v1\n";

  miro.agent = {
    siteId = "site-b";
    # Dev-only key (insecure; see keys/dev/README.md).
    sitePrivateKeyFile = ../../keys/dev/site-b.key;
  };

  miro.inference = {
    # smollm2-360m-instruct-q8_0.gguf
    modelSha256 = "48ab3034d0dd401fbc721eb1df3217902fee7dab9078992d66431f09b7750201";
    extraSettings.ctx-size = lib.mkDefault 1024;
  };
}
