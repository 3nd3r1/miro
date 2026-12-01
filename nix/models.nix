{ pkgs }:
{
  qwen25-05b = rec {
    name = "qwen2.5-0.5b-instruct-q4_k_m.gguf";
    sha256 = "74a4da8c9fdbcd15bd1f6d01d621410d31c6fc00986f5eb687824e7b93d7a9db";
    size = 491400032;

    # Hub/test-driver side only: never reference `file` inside a site NixOS closure.
    file = pkgs.fetchurl {
      url = "https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct-GGUF/resolve/9217f5db79a29953eb74d5343926648285ec7e67/${name}";
      inherit sha256;
    };
  };

  smollm2-360m = rec {
    name = "smollm2-360m-instruct-q8_0.gguf";
    sha256 = "48ab3034d0dd401fbc721eb1df3217902fee7dab9078992d66431f09b7750201";
    size = 386404992;

    # Hub/test-driver side only: never reference `file` inside a site NixOS closure.
    file = pkgs.fetchurl {
      url = "https://huggingface.co/HuggingFaceTB/SmolLM2-360M-Instruct-GGUF/resolve/593b5a2e04c8f3e4ee880263f93e0bd2901ad47f/${name}";
      inherit sha256;
    };
  };
}
