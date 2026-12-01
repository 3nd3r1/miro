{ lib, ... }:
{
  imports = [ ./common.nix ];

  networking.hostName = "site-c";

  environment.etc."miro-release".text = lib.mkDefault "qwen25-05b-v2\n";

  miro.agent = {
    siteId = "site-c";
    # Dev-only key (insecure; see keys/dev/README.md).
    sitePrivateKeyFile = ../../keys/dev/site-c.key;
  };

  miro.inference = {
    # qwen2.5-0.5b-instruct-q4_k_m.gguf
    modelSha256 = "74a4da8c9fdbcd15bd1f6d01d621410d31c6fc00986f5eb687824e7b93d7a9db";
    extraSettings.ctx-size = lib.mkDefault 4096;
  };
}
