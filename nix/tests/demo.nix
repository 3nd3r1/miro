{
  pkgs,
  models,
  miroPackages,
}:
let
  v1Model = models.smollm2-360m;
  v2Model = models.qwen25-05b;
  devKeys = ../../keys/dev;
  evalsDir = ../../evals;
  testCommon = import ./common.nix { inherit pkgs; };

  siteABase = testCommon.mkOfflineSite {
    siteModule = ../sites/site-a.nix;
    healthTimeout = "25s";
  };

  siteBBase = testCommon.mkOfflineSite {
    siteModule = ../sites/site-b.nix;
    healthTimeout = "25s";
  };
in
pkgs.testers.runNixOSTest {
  name = "e2e-demo";

  nodes = {
    # Air-gapped site VMs start on an initial boot generation with no models delivered yet.
    site_a = {
      imports = [ siteABase ];
      environment.etc."miro-release".text = pkgs.lib.mkForce "boot\n";
    };

    site_b = {
      imports = [ siteBBase ];
      environment.etc."miro-release".text = pkgs.lib.mkForce "boot\n";
    };

    # Target v1 closures (smollm2-360m) built with identical VM test modules.
    site_a_v1 = {
      imports = [ siteABase ];
      environment.etc."miro-release".text = pkgs.lib.mkForce "v1-smollm2\n";
      miro.inference.modelSha256 = pkgs.lib.mkForce v1Model.sha256;
      miro.inference.extraSettings.ctx-size = pkgs.lib.mkForce 1024;
    };

    site_b_v1 = {
      imports = [ siteBBase ];
      environment.etc."miro-release".text = pkgs.lib.mkForce "v1-smollm2\n";
      miro.inference.modelSha256 = pkgs.lib.mkForce v1Model.sha256;
      miro.inference.extraSettings.ctx-size = pkgs.lib.mkForce 1024;
    };

    # Target v2 closures (qwen25-05b) built with identical VM test modules.
    site_a_v2 = {
      imports = [ siteABase ];
      environment.etc."miro-release".text = pkgs.lib.mkForce "v2-qwen25\n";
      miro.inference.modelSha256 = pkgs.lib.mkForce v2Model.sha256;
      miro.inference.extraSettings.ctx-size = pkgs.lib.mkForce 1024;
    };

    site_b_v2 = {
      imports = [ siteBBase ];
      environment.etc."miro-release".text = pkgs.lib.mkForce "v2-qwen25\n";
      miro.inference.modelSha256 = pkgs.lib.mkForce v2Model.sha256;
      miro.inference.extraSettings.ctx-size = pkgs.lib.mkForce 1024;
    };

    hub =
      { nodes, ... }:
      testCommon.mkHub {
        inherit miroPackages;
        diskSize = 8192;
        additionalPaths = [
          nodes.site_a_v1.system.build.toplevel
          nodes.site_b_v1.system.build.toplevel
          nodes.site_a_v2.system.build.toplevel
          nodes.site_b_v2.system.build.toplevel
          v1Model.file
          v2Model.file
          devKeys
          evalsDir
        ];
      };
  };

  testScript =
    { nodes, ... }:
    let
      siteAV1Path = "${nodes.site_a_v1.system.build.toplevel}";
      siteBV1Path = "${nodes.site_b_v1.system.build.toplevel}";
      siteAV2Path = "${nodes.site_a_v2.system.build.toplevel}";
      siteBV2Path = "${nodes.site_b_v2.system.build.toplevel}";
    in
    ''
      import datetime
      import json
      import os
      import re
      import shutil
      from pathlib import Path

      site_a_v1 = "${siteAV1Path}"
      site_b_v1 = "${siteBV1Path}"
      site_a_v2 = "${siteAV2Path}"
      site_b_v2 = "${siteBV2Path}"

      v1_file = "${v1Model.file}"
      v1_name = "${v1Model.name}"
      v1_sha = "${v1Model.sha256}"

      v2_file = "${v2Model.file}"
      v2_name = "${v2Model.name}"
      v2_sha = "${v2Model.sha256}"

      dev_keys = "${devKeys}"
      evals_dir = "${evalsDir}"
      hub_key = f"{dev_keys}/hub.key"
      nix_key = f"{dev_keys}/nix-cache.sec"
      hub_state = "/var/lib/miro-hub/state.json"
      out_root = Path(os.environ["out"])

      def extract_site_card(html: str, site_id: str) -> str:
        match = re.search(
          rf'<article class="site-card" data-site="{re.escape(site_id)}">.*?</article>',
          html,
          re.DOTALL,
        )
        assert match is not None, f"missing site card for {site_id} in HTML"
        return match.group(0)

      def deliver_bundle(site_vm, hub_bundle_dir: str, bundle_name: str, staging_sub: str) -> None:
        hub.copy_from_machine(hub_bundle_dir, f"courier/{staging_sub}")
        host_bundle = out_root / "courier" / staging_sub / bundle_name
        assert (host_bundle / "manifest.json").is_file()
        assert (host_bundle / "manifest.sig").is_file()
        site_vm.copy_from_host(str(host_bundle), f"/var/lib/miro/transfer/.{bundle_name}-staging")
        site_vm.succeed(
          f"mv /var/lib/miro/transfer/.{bundle_name}-staging /var/lib/miro/transfer/inbound/{bundle_name}"
        )
        shutil.rmtree(out_root / "courier" / staging_sub)

      def return_status(site_vm, tag: str) -> None:
        site_vm.copy_from_machine("/var/lib/miro/transfer/status-out", f"courier/{tag}")
        host_status = out_root / "courier" / tag / "status-out"
        assert (host_status / "status.json").is_file()
        assert (host_status / "status.sig").is_file()
        hub.copy_from_host(str(host_status), f"/var/lib/miro-hub/status-in/{tag}")
        hub.succeed(
          f"miro import-status --state {hub_state} --site-keys-dir {dev_keys} /var/lib/miro-hub/status-in/{tag}"
        )
        shutil.rmtree(out_root / "courier" / tag)

      def wait_for_rollout_events(site_vm, expected_count: int) -> None:
        site_vm.wait_until_succeeds(
          f"test -f /var/lib/miro/transfer/status-out/status.sig && "
          f"test \"$(jq '.rollout_events | length' /var/lib/miro/transfer/status-out/status.json)\" -eq {expected_count}",
          timeout=datetime.timedelta(seconds=240),
        )
        site_vm.wait_until_succeeds(
          "test \"$(systemctl show -p ActiveState --value miro-agent.service)\" = inactive",
          timeout=datetime.timedelta(seconds=60),
        )

      def assert_inference_serving(site_vm) -> None:
        site_vm.wait_for_open_port(8080)
        site_vm.wait_until_succeeds("curl -fsS http://127.0.0.1:8080/health")
        payload = json.dumps({
          "messages": [{"role": "user", "content": "What is the capital of France? Reply with one word."}],
          "temperature": 0,
          "max_tokens": 16,
        })
        resp = site_vm.succeed(
          f"curl -fsS -H 'Content-Type: application/json' -d '{payload}' http://127.0.0.1:8080/v1/chat/completions"
        )
        content = json.loads(resp)["choices"][0]["message"]["content"].strip()
        assert len(content) > 0, f"expected non-empty completion, got {resp}"

      hub.start()
      site_a.start()
      site_b.start()
      hub.wait_for_unit("multi-user.target")
      site_a.wait_for_unit("multi-user.target")
      site_b.wait_for_unit("multi-user.target")
      site_a.wait_for_unit("miro-agent.path")
      site_b.wait_for_unit("miro-agent.path")

      # 1. Verify air-gap, Nix signature enforcement, and distinct per-site ed25519 keys on both sites.
      for name, vm in [("site-a", site_a), ("site-b", site_b)]:
        ifaces = vm.succeed("ls /sys/class/net").strip().split()
        assert ifaces == ["lo"], f"{name}: expected only loopback interface, got {ifaces}"
        nix_conf = vm.succeed("cat /etc/nix/nix.conf")
        assert "require-sigs = true" in nix_conf, f"{name}: {nix_conf}"
        assert "miro-dev-1:" in nix_conf, f"{name}: {nix_conf}"
        assert "cache.nixos.org" not in nix_conf, f"{name}: {nix_conf}"
        assert vm.succeed("cat /etc/miro-release").strip() == "boot"

      site_a_unit = site_a.succeed("systemctl cat miro-agent.service")
      site_b_unit = site_b.succeed("systemctl cat miro-agent.service")
      site_a_key_match = re.search(r"--site-key\s+(\S+)", site_a_unit)
      site_b_key_match = re.search(r"--site-key\s+(\S+)", site_b_unit)
      assert site_a_key_match and site_b_key_match
      assert site_a_key_match.group(1) != site_b_key_match.group(1), "sites must use distinct private keys"
      site_a_pub = hub.succeed(f"cat {dev_keys}/site-a.pub").strip()
      site_b_pub = hub.succeed(f"cat {dev_keys}/site-b.pub").strip()
      assert site_a_pub != site_b_pub, "site public keys must be distinct"

      # 2. Establish baseline v1 (smollm2-360m, seq=1) on both site-a and site-b.
      hub.succeed(
        f"miro export --state {hub_state} --system {site_a_v1} "
        f"--model {v1_file} --model-name {v1_name} "
        f"--eval {evals_dir}/smoke-v1.json "
        f"--hub-key {hub_key} --nix-key {nix_key} "
        f"site-a /var/lib/miro-hub/outbound/site-a-seq-0001"
      )
      hub.succeed(
        f"miro export --state {hub_state} --system {site_b_v1} "
        f"--model {v1_file} --model-name {v1_name} "
        f"--eval {evals_dir}/smoke-v1.json "
        f"--hub-key {hub_key} --nix-key {nix_key} "
        f"site-b /var/lib/miro-hub/outbound/site-b-seq-0001"
      )

      deliver_bundle(site_a, "/var/lib/miro-hub/outbound/site-a-seq-0001", "site-a-seq-0001", "out-a-1")
      deliver_bundle(site_b, "/var/lib/miro-hub/outbound/site-b-seq-0001", "site-b-seq-0001", "out-b-1")

      wait_for_rollout_events(site_a, 1)
      wait_for_rollout_events(site_b, 1)

      assert site_a.succeed("cat /etc/miro-release").strip() == "v1-smollm2"
      assert site_a.succeed("readlink -f /run/current-system").strip() == site_a_v1
      site_a.succeed(f"test -f /var/lib/miro/models/{v1_sha}")
      assert_inference_serving(site_a)

      assert site_b.succeed("cat /etc/miro-release").strip() == "v1-smollm2"
      assert site_b.succeed("readlink -f /run/current-system").strip() == site_b_v1
      site_b.succeed(f"test -f /var/lib/miro/models/{v1_sha}")
      assert_inference_serving(site_b)

      return_status(site_a, "status-a-1")
      return_status(site_b, "status-b-1")

      v1_json = json.loads(hub.succeed(f"miro status --state {hub_state} --json"))
      for site_id, expected_sys in [("site-a", site_a_v1), ("site-b", site_b_v1)]:
        st = v1_json["sites"][site_id]
        assert not st.get("pending_bundles"), st
        assert st["actual"]["last_applied_sequence"] == 1, st
        assert st["actual"]["current_system"] == expected_sys, st
        assert st["actual"]["current_model_sha256"] == v1_sha, st
        assert st["actual"]["health"]["healthy"] is True, st
        assert st["actual"]["eval_result"]["suite"] == "smoke-v1", st
        assert st["actual"]["eval_result"]["passed"] is True, st

      # 3. Target both sites at v2 (qwen25-05b, seq=2): site-a gets passing eval, site-b gets failing eval.
      hub.succeed(
        f"miro export --state {hub_state} --system {site_a_v2} "
        f"--model {v2_file} --model-name {v2_name} "
        f"--eval {evals_dir}/basic.json "
        f"--hub-key {hub_key} --nix-key {nix_key} "
        f"site-a /var/lib/miro-hub/outbound/site-a-seq-0002"
      )
      hub.succeed(
        f"miro export --state {hub_state} --system {site_b_v2} "
        f"--model {v2_file} --model-name {v2_name} "
        f"--eval {evals_dir}/failing.json "
        f"--hub-key {hub_key} --nix-key {nix_key} "
        f"site-b /var/lib/miro-hub/outbound/site-b-seq-0002"
      )

      deliver_bundle(site_a, "/var/lib/miro-hub/outbound/site-a-seq-0002", "site-a-seq-0002", "out-a-2")
      deliver_bundle(site_b, "/var/lib/miro-hub/outbound/site-b-seq-0002", "site-b-seq-0002", "out-b-2")

      wait_for_rollout_events(site_a, 2)
      wait_for_rollout_events(site_b, 2)

      # site-a passes eval and commits v2.
      assert site_a.succeed("cat /etc/miro-release").strip() == "v2-qwen25"
      assert site_a.succeed("readlink -f /run/current-system").strip() == site_a_v2
      site_a.succeed(f"test -f /var/lib/miro/models/{v2_sha}")
      assert_inference_serving(site_a)

      # site-b fails eval and automatically rolls back to healthy v1.
      assert site_b.succeed("cat /etc/miro-release").strip() == "v1-smollm2"
      assert site_b.succeed("readlink -f /run/current-system").strip() == site_b_v1
      assert_inference_serving(site_b)

      # 4. Courier returns signed status from both sites; verify hub CLI and miro serve dashboard.
      return_status(site_a, "status-a-2")
      return_status(site_b, "status-b-2")

      v2_cli_text = hub.succeed(f"miro status --state {hub_state}")
      print(v2_cli_text)
      v2_cli_json = json.loads(hub.succeed(f"miro status --state {hub_state} --json"))

      hub.succeed(
        f"systemd-run --unit=miro-serve miro serve --state {hub_state} --listen 127.0.0.1:8090"
      )
      hub.wait_until_succeeds("curl -fsS http://127.0.0.1:8090/healthz | grep -qx ok")

      api_v2 = json.loads(hub.succeed("curl -fsS http://127.0.0.1:8090/api/status"))
      assert api_v2 == v2_cli_json, f"/api/status mismatch: {api_v2}"

      site_a_state = api_v2["sites"]["site-a"]
      assert not site_a_state.get("pending_bundles"), site_a_state
      assert site_a_state["desired"]["sequence"] == 2, site_a_state
      assert site_a_state["actual"]["last_applied_sequence"] == 2, site_a_state
      assert site_a_state["actual"]["current_system"] == site_a_v2, site_a_state
      assert site_a_state["actual"]["current_model_sha256"] == v2_sha, site_a_state
      assert site_a_state["actual"]["health"]["healthy"] is True, site_a_state
      assert site_a_state["actual"]["eval_result"]["suite"] == "basic-smoke", site_a_state
      assert site_a_state["actual"]["eval_result"]["passed"] is True, site_a_state

      site_b_state = api_v2["sites"]["site-b"]
      assert not site_b_state.get("pending_bundles"), site_b_state
      assert site_b_state["desired"]["sequence"] == 2, site_b_state
      assert site_b_state["actual"]["last_applied_sequence"] == 1, site_b_state
      assert site_b_state["actual"]["current_system"] == site_b_v1, site_b_state
      assert site_b_state["actual"]["current_model_sha256"] == v1_sha, site_b_state
      assert site_b_state["actual"]["health"]["healthy"] is True, site_b_state
      assert site_b_state["actual"]["eval_result"]["suite"] == "failing-gate", site_b_state
      assert site_b_state["actual"]["eval_result"]["passed"] is False, site_b_state
      assert site_b_state["actual"]["rollout_events"][1]["outcome"] == "rolled_back", site_b_state
      assert "eval gate failed" in site_b_state["actual"]["rollout_events"][1]["reason"], site_b_state

      dash_v2 = hub.succeed("curl -fsS http://127.0.0.1:8090/")
      assert "Pending Bundles (Awaiting Status)" not in dash_v2, dash_v2

      card_a = extract_site_card(dash_v2, "site-a")
      assert "In Sync" in card_a, card_a
      assert "Healthy" in card_a, card_a
      assert site_a_v2 in card_a, card_a
      assert v2_name in card_a, card_a
      assert "basic-smoke" in card_a, card_a

      card_b = extract_site_card(dash_v2, "site-b")
      assert "Rolled Back" in card_b, card_b
      assert "Healthy" in card_b, card_b
      assert site_b_v1 in card_b, card_b
      assert site_b_v2 in card_b, card_b
      assert v1_sha in card_b, card_b
      assert "failing-gate" in card_b, card_b
      assert "eval gate failed:" in card_b, card_b

      # 5. Replay the older validly-signed seq=1 bundle to site-a and verify rejection on site and hub.
      site_a.succeed(
        "cp -al /var/lib/miro/transfer/inbound/site-a-seq-0001 /var/lib/miro/transfer/.replay-seq-1 && "
        "mv /var/lib/miro/transfer/.replay-seq-1 /var/lib/miro/transfer/inbound/replay-seq-1"
      )
      wait_for_rollout_events(site_a, 3)

      assert site_a.succeed("cat /etc/miro-release").strip() == "v2-qwen25"
      assert site_a.succeed("readlink -f /run/current-system").strip() == site_a_v2
      assert_inference_serving(site_a)

      return_status(site_a, "status-a-3")

      api_final = json.loads(hub.succeed("curl -fsS http://127.0.0.1:8090/api/status"))
      a_events = api_final["sites"]["site-a"]["actual"]["rollout_events"]
      assert len(a_events) == 3, a_events
      assert a_events[2]["sequence"] == 1, a_events
      assert a_events[2]["outcome"] == "rejected", a_events
      assert "replayed or stale sequence" in a_events[2]["reason"], a_events
      assert api_final["sites"]["site-a"]["actual"]["current_system"] == site_a_v2, api_final

      dash_final = hub.succeed("curl -fsS http://127.0.0.1:8090/")
      card_a_final = extract_site_card(dash_final, "site-a")
      assert "In Sync" in card_a_final, card_a_final
      assert "Healthy" in card_a_final, card_a_final
      assert "rejected" in card_a_final, card_a_final
      assert "replayed or stale sequence" in card_a_final, card_a_final

      hub.succeed("systemctl stop miro-serve")
      if (out_root / "courier").exists():
        shutil.rmtree(out_root / "courier")
    '';
}
