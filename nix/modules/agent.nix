{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.miro.agent;
  miroPkgs = import ../packages.nix { inherit pkgs; };
  stateDir = builtins.dirOf cfg.statePath;
  inferenceEnabled = (config.miro.inference.enable or false);
in
{
  options.miro.agent = {
    enable = lib.mkEnableOption "Miro offline site reconciliation agent";

    siteId = lib.mkOption {
      type = lib.types.str;
      default = config.networking.hostName;
      description = "Site identifier verified against incoming bundle manifests.";
    };

    package = lib.mkOption {
      type = lib.types.package;
      default = miroPkgs.miro-agent;
      description = "Package providing the miro-agent binary.";
    };

    inboundDir = lib.mkOption {
      type = lib.types.str;
      default = "/var/lib/miro/transfer/inbound";
      description = "Directory where the courier drops incoming bundles.";
    };

    statusOutDir = lib.mkOption {
      type = lib.types.str;
      default = "/var/lib/miro/transfer/status-out";
      description = "Directory where the agent writes status bundles for the courier.";
    };

    statePath = lib.mkOption {
      type = lib.types.str;
      default = "/var/lib/miro/agent-state.json";
      description = "Path to the persisted agent reconciliation state JSON file.";
    };

    modelsDir = lib.mkOption {
      type = lib.types.str;
      default = "/var/lib/miro/models";
      description = "Content-addressed directory for GGUF model weights outside the Nix store.";
    };

    healthUrl = lib.mkOption {
      type = lib.types.str;
      default = "http://127.0.0.1:8080/health";
      description = "Local inference health endpoint probed after activation.";
    };

    healthTimeout = lib.mkOption {
      type = lib.types.str;
      default = "60s";
      description = "Maximum duration to wait for the local inference health endpoint.";
    };

    inferenceUrl = lib.mkOption {
      type = lib.types.str;
      default = "http://127.0.0.1:8080";
      description = "Local OpenAI-compatible inference base URL used by the eval gate.";
    };

    evalTimeout = lib.mkOption {
      type = lib.types.str;
      default = "120s";
      description = "Maximum duration to run a bundle eval suite against local inference.";
    };

    inferenceUnit = lib.mkOption {
      type = lib.types.str;
      default = "llama-cpp.service";
      description = "Systemd unit ensured active after system activation (empty to skip).";
    };

    trustedNixPublicKeys = lib.mkOption {
      type = lib.types.listOf lib.types.str;
      default = [ ];
      description = "Nix binary cache public keys trusted by this offline site.";
    };

    hubPublicKeyFile = lib.mkOption {
      type = lib.types.nullOr (lib.types.either lib.types.path lib.types.str);
      default = null;
      description = "Path to the trusted hub ed25519 public key PEM for verifying manifest.sig.";
    };

    sitePrivateKeyFile = lib.mkOption {
      type = lib.types.nullOr (lib.types.either lib.types.path lib.types.str);
      default = null;
      description = "Path to this site's ed25519 private key PEM for signing status.sig.";
    };
  };

  config = lib.mkIf cfg.enable {
    assertions = [
      {
        assertion = cfg.siteId != "";
        message = "miro.agent.siteId must be non-empty";
      }
      {
        assertion = !(lib.hasPrefix "/nix/store" cfg.modelsDir);
        message = "miro.agent.modelsDir must live outside /nix/store";
      }
      {
        assertion = cfg.trustedNixPublicKeys != [ ];
        message = "miro.agent.trustedNixPublicKeys must contain at least one hub public key";
      }
      {
        assertion = cfg.hubPublicKeyFile != null;
        message = "miro.agent.hubPublicKeyFile must be set";
      }
      {
        assertion = cfg.sitePrivateKeyFile != null;
        message = "miro.agent.sitePrivateKeyFile must be set";
      }
    ];

    # Air-gapped site: disable all remote substituters and trust only hub Nix binary cache key(s).
    system.switch.enable = true;

    nix.settings = {
      substituters = lib.mkForce [ ];
      trusted-substituters = lib.mkForce [ ];
      require-sigs = lib.mkForce true;
      trusted-public-keys = lib.mkForce cfg.trustedNixPublicKeys;
      experimental-features = [ "nix-command" ];
    };

    systemd.tmpfiles.rules =
      [
        "d ${stateDir} 0755 root root -"
        "d /var/lib/miro/transfer 0755 root root -"
        "d ${cfg.inboundDir} 0755 root root -"
        "d ${cfg.statusOutDir} 0755 root root -"
      ]
      ++ lib.optional (!inferenceEnabled) "d ${cfg.modelsDir} 0755 root root -";

    systemd.services.miro-agent = {
      description = "Miro offline site reconciliation agent";
      after = [
        "local-fs.target"
        "systemd-tmpfiles-setup.service"
      ];
      wants = [ "nix-daemon.socket" ];
      path = [
        config.nix.package
        pkgs.systemd
        pkgs.coreutils
      ];
      restartIfChanged = false;
      stopIfChanged = false;
      serviceConfig = {
        Type = "oneshot";
        ExecStart = lib.escapeShellArgs [
          "${cfg.package}/bin/miro-agent"
          "reconcile"
          "--site"
          cfg.siteId
          "--inbound"
          cfg.inboundDir
          "--status-out"
          cfg.statusOutDir
          "--state"
          cfg.statePath
          "--models-dir"
          cfg.modelsDir
          "--health-url"
          cfg.healthUrl
          "--health-timeout"
          cfg.healthTimeout
          "--inference-url"
          cfg.inferenceUrl
          "--eval-timeout"
          cfg.evalTimeout
          "--inference-unit"
          cfg.inferenceUnit
          "--hub-pub-key"
          "${cfg.hubPublicKeyFile}"
          "--site-key"
          "${cfg.sitePrivateKeyFile}"
        ];
      };
    };

    systemd.paths.miro-agent = {
      description = "Watch Miro inbound bundle directory";
      wantedBy = [ "multi-user.target" ];
      pathConfig = {
        PathModified = cfg.inboundDir;
        MakeDirectory = true;
        Unit = "miro-agent.service";
      };
    };
  };
}
