{
  pkgs,
  models,
  miroPackages,
}:
let
  model = models.qwen25-05b;
  devKeys = ../../keys/dev;
  evalsDir = ../../evals;

  siteABase = {
    imports = [ ../sites/site-a.nix ];

    # QEMU VM tests boot via direct kernel/initrd without a GRUB boot disk.
    boot.loader.grub.enable = pkgs.lib.mkForce false;

    virtualisation = {
      vlans = [ ];
      qemu.networkingOptions = pkgs.lib.mkForce [ "-nic none" ];
      memorySize = 2048;
      cores = 2;
      diskSize = 6144;
      writableStore = true;
      writableStoreUseTmpfs = false;
    };

    environment.systemPackages = with pkgs; [
      curl
      jq
    ];

    miro.agent.healthTimeout = pkgs.lib.mkForce "25s";
  };
in
pkgs.testers.runNixOSTest {
  name = "e2e-loop";

  nodes = {
    site_a = {
      imports = [ siteABase ];
      environment.etc."miro-release".text = "v1\n";
    };

    # Target generation closure built with identical VM test modules so
    # switch-to-configuration keeps the test backdoor and filesystems intact.
    site_a_v2 = {
      imports = [ siteABase ];
      environment.etc."miro-release".text = "v2\n";
      miro.inference.extraSettings.ctx-size = pkgs.lib.mkForce 1024;
    };

    # Broken generation whose llama-cpp references a missing model file so
    # ConditionPathExists prevents inference startup and health checks time out.
    site_a_v3_broken = {
      imports = [ siteABase ];
      environment.etc."miro-release".text = "v3-broken\n";
      miro.inference.modelSha256 = pkgs.lib.mkForce "0000000000000000000000000000000000000000000000000000000000000000";
    };

    # Healthy-server generation delivered with a failing eval suite to verify
    # eval-gate rollback even when /health succeeds.
    site_a_v4_bad_eval = {
      imports = [ siteABase ];
      environment.etc."miro-release".text = "v4-eval\n";
      miro.inference.extraSettings.ctx-size = pkgs.lib.mkForce 1024;
    };

    hub =
      { nodes, ... }:
      {
        virtualisation = {
          memorySize = 1024;
          cores = 2;
          diskSize = 6144;
          writableStore = true;
          writableStoreUseTmpfs = false;
          additionalPaths = [
            nodes.site_a_v2.system.build.toplevel
            nodes.site_a_v3_broken.system.build.toplevel
            nodes.site_a_v4_bad_eval.system.build.toplevel
            model.file
            devKeys
            evalsDir
          ];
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
  };

  testScript =
    { nodes, ... }:
    let
      siteAV2Path = "${nodes.site_a_v2.system.build.toplevel}";
      siteAV3BrokenPath = "${nodes.site_a_v3_broken.system.build.toplevel}";
      siteAV4BadEvalPath = "${nodes.site_a_v4_bad_eval.system.build.toplevel}";
    in
    ''
      import datetime
      import json
      import os
      import shutil
      from pathlib import Path

      site_a_v2 = "${siteAV2Path}"
      site_a_v3_broken = "${siteAV3BrokenPath}"
      site_a_v4_bad_eval = "${siteAV4BadEvalPath}"
      model_file = "${model.file}"
      model_name = "${model.name}"
      model_sha256 = "${model.sha256}"
      dev_keys = "${devKeys}"
      evals_dir = "${evalsDir}"
      hub_key = f"{dev_keys}/hub.key"
      nix_key = f"{dev_keys}/nix-cache.sec"
      hub_state = "/var/lib/miro-hub/state.json"
      out_root = Path(os.environ["out"])

      hub.start()
      site_a.start()
      hub.wait_for_unit("multi-user.target")
      site_a.wait_for_unit("multi-user.target")
      site_a.wait_for_unit("miro-agent.path")

      # Confirm site-a has no network beyond loopback, enforces require-sigs, trusts only hub Nix key, and boots on v1.
      ifaces = site_a.succeed("ls /sys/class/net").strip().split()
      assert ifaces == ["lo"], f"expected only loopback interface, got {ifaces}"
      nix_conf = site_a.succeed("cat /etc/nix/nix.conf")
      assert "require-sigs = true" in nix_conf, nix_conf
      assert "miro-dev-1:" in nix_conf, nix_conf
      assert "cache.nixos.org" not in nix_conf, nix_conf
      assert site_a.succeed("cat /etc/miro-release").strip() == "v1"
      site_a.fail(f"test -e /var/lib/miro/models/{model_sha256}")

      # 1. Hub exports a signed bundle for site-a v2 (signed Nix cache + manifest.sig + passing eval suite).
      hub.succeed(
        f"miro export --state {hub_state} --system {site_a_v2} "
        f"--model {model_file} --model-name {model_name} "
        f"--eval {evals_dir}/basic.json "
        f"--hub-key {hub_key} --nix-key {nix_key} "
        f"site-a /var/lib/miro-hub/outbound/site-a-seq-0001"
      )
      hub.succeed("test -f /var/lib/miro-hub/outbound/site-a-seq-0001/manifest.sig")
      hub.succeed("test -f /var/lib/miro-hub/outbound/site-a-seq-0001/eval/basic.json")
      hub.succeed("grep -q '^Sig: miro-dev-1:' /var/lib/miro-hub/outbound/site-a-seq-0001/cache/*.narinfo")

      before_status = hub.succeed(f"miro status --state {hub_state}")
      assert "desired: seq=1" in before_status, before_status
      assert "actual:  none" in before_status, before_status
      assert "site-a-seq-0001(seq=1)" in before_status, before_status

      # 2. Courier pulls the signed bundle off the hub onto the host transfer staging area.
      hub.copy_from_machine("/var/lib/miro-hub/outbound/site-a-seq-0001", "courier/outbound")
      bundle_host_dir = out_root / "courier" / "outbound" / "site-a-seq-0001"
      assert (bundle_host_dir / "manifest.json").is_file()
      assert (bundle_host_dir / "manifest.sig").is_file()
      assert (bundle_host_dir / "eval" / "basic.json").is_file()

      # 3. Partial copy test: deliver cache/, eval/, manifest.json, and manifest.sig without models/<sha256>.
      site_a.copy_from_host(str(bundle_host_dir / "cache"), "/var/lib/miro/transfer/.seq1-staging/cache")
      site_a.copy_from_host(str(bundle_host_dir / "eval"), "/var/lib/miro/transfer/.seq1-staging/eval")
      site_a.copy_from_host(
        str(bundle_host_dir / "manifest.json"),
        "/var/lib/miro/transfer/.seq1-staging/manifest.json",
      )
      site_a.copy_from_host(
        str(bundle_host_dir / "manifest.sig"),
        "/var/lib/miro/transfer/.seq1-staging/manifest.sig",
      )
      site_a.succeed("mv /var/lib/miro/transfer/.seq1-staging /var/lib/miro/transfer/inbound/site-a-seq-0001")

      # miro-agent.path triggers miro-agent, which must defer the incomplete bundle.
      site_a.wait_until_succeeds(
        "journalctl -u miro-agent.service --no-pager | grep -q 'deferring incomplete bundle'"
      )
      site_a.wait_until_succeeds(
        "test \"$(systemctl show -p ActiveState --value miro-agent.service)\" = inactive"
      )
      assert site_a.succeed("cat /etc/miro-release").strip() == "v1"
      site_a.fail("test -e /var/lib/miro/agent-state.json")
      site_a.fail("test -e /var/lib/miro/transfer/status-out/status.json")

      # 4. Courier completes the bundle with model weights and atomically places it in inbound/.
      site_a.succeed("mv /var/lib/miro/transfer/inbound/site-a-seq-0001 /var/lib/miro/transfer/.seq1-staging")
      site_a.copy_from_host(str(bundle_host_dir / "models"), "/var/lib/miro/transfer/.seq1-staging/models")
      site_a.succeed("mv /var/lib/miro/transfer/.seq1-staging /var/lib/miro/transfer/inbound/site-a-seq-0001")

      # Clean up the large outbound bundle from $out so the check output stays small.
      shutil.rmtree(out_root / "courier" / "outbound")

      # 5. Wait for miro-agent.path -> miro-agent.service to verify signatures, activate v2, and write signed status.
      site_a.wait_until_succeeds(
        "test -f /var/lib/miro/transfer/status-out/status.sig",
        timeout=datetime.timedelta(seconds=180),
      )
      site_a.wait_until_succeeds(
        "test \"$(systemctl show -p ActiveState --value miro-agent.service)\" != activating",
        timeout=datetime.timedelta(seconds=60),
      )
      state = site_a.succeed("systemctl show -p ActiveState --value miro-agent.service").strip()
      assert state == "inactive", f"miro-agent.service ended in state {state!r}"

      # Verify site-a is now running generation v2 and serving llama.cpp.
      assert site_a.succeed("cat /etc/miro-release").strip() == "v2"
      current_sys = site_a.succeed("readlink -f /run/current-system").strip()
      assert current_sys == site_a_v2, f"expected {site_a_v2}, got {current_sys}"
      site_a.succeed(f"test -f /var/lib/miro/models/{model_sha256}")
      site_a.wait_for_open_port(8080)
      site_a.wait_until_succeeds("curl -fsS http://127.0.0.1:8080/health")

      payload = json.dumps({
        "messages": [{"role": "user", "content": "Reply with the single word: PONG"}],
        "temperature": 0,
        "max_tokens": 16,
      })
      resp = site_a.succeed(
        f"curl -fsS -H 'Content-Type: application/json' -d '{payload}' http://127.0.0.1:8080/v1/chat/completions"
      )
      completion = json.loads(resp)["choices"][0]["message"]["content"].strip()
      assert len(completion) > 0, f"expected non-empty completion, got {resp}"

      # 6. Courier carries signed status-out/ back to the hub.
      site_a.copy_from_machine("/var/lib/miro/transfer/status-out", "courier/status-1")
      status_host_dir = out_root / "courier" / "status-1" / "status-out"
      assert (status_host_dir / "status.json").is_file()
      assert (status_host_dir / "status.sig").is_file()
      hub.copy_from_host(str(status_host_dir), "/var/lib/miro-hub/status-in/site-a-1")

      # 7. Hub verifies status.sig and reports site-a updated and healthy.
      hub.succeed(
        f"miro import-status --state {hub_state} --site-keys-dir {dev_keys} /var/lib/miro-hub/status-in/site-a-1"
      )
      after_status = hub.succeed(f"miro status --state {hub_state}")
      print(after_status)
      assert "site: site-a" in after_status, after_status
      assert f"desired: seq=1 system={site_a_v2} model={model_sha256}" in after_status, after_status
      assert f"system={site_a_v2} model={model_sha256} health=healthy (ok)" in after_status, after_status
      assert "eval:    basic-smoke passed (2/2, threshold=100%)" in after_status, after_status
      assert "pending: none" in after_status, after_status

      # Start miro serve on the hub VM and confirm the HTML dashboard reflects in-sync healthy state.
      hub.succeed(
        f"systemd-run --unit=miro-serve miro serve --state {hub_state} --listen 127.0.0.1:8090"
      )
      hub.wait_until_succeeds("curl -fsS http://127.0.0.1:8090/healthz | grep -qx ok")
      dash_v2 = hub.succeed("curl -fsS http://127.0.0.1:8090/")
      assert 'data-site="site-a"' in dash_v2, dash_v2
      assert "In Sync" in dash_v2, dash_v2
      assert "Healthy" in dash_v2, dash_v2
      assert site_a_v2 in dash_v2, dash_v2
      assert model_name in dash_v2, dash_v2
      assert "basic-smoke" in dash_v2, dash_v2
      assert "Pending Bundles (Awaiting Status)" not in dash_v2, dash_v2

      # 8. Deliver a tampered/bad-signature bundle to site-a and verify rejection without changing v2.
      site_a.succeed(
        "mkdir -p /var/lib/miro/transfer/.tampered && "
        "cp /var/lib/miro/transfer/inbound/site-a-seq-0001/manifest.sig /var/lib/miro/transfer/.tampered/manifest.sig && "
        "jq '.sequence = 2 | .bundle_id = \"site-a-seq-0002-tampered\"' "
        "/var/lib/miro/transfer/inbound/site-a-seq-0001/manifest.json > /var/lib/miro/transfer/.tampered/manifest.json && "
        "mv /var/lib/miro/transfer/.tampered /var/lib/miro/transfer/inbound/site-a-seq-0002-tampered"
      )
      site_a.wait_until_succeeds(
        "test \"$(jq '.rollout_events | length' /var/lib/miro/transfer/status-out/status.json)\" -eq 2",
        timeout=datetime.timedelta(seconds=60),
      )
      site_a.wait_until_succeeds(
        "test \"$(systemctl show -p ActiveState --value miro-agent.service)\" = inactive"
      )
      assert site_a.succeed("cat /etc/miro-release").strip() == "v2"
      assert site_a.succeed("readlink -f /run/current-system").strip() == site_a_v2

      # 9. Deliver a validly signed replayed bundle (seq=1 <= last_applied_sequence 1) in a new inbound directory.
      site_a.succeed(
        "cp -al /var/lib/miro/transfer/inbound/site-a-seq-0001 /var/lib/miro/transfer/.replay-seq-1 && "
        "mv /var/lib/miro/transfer/.replay-seq-1 /var/lib/miro/transfer/inbound/replay-seq-1"
      )
      site_a.wait_until_succeeds(
        "test \"$(jq '.rollout_events | length' /var/lib/miro/transfer/status-out/status.json)\" -eq 3",
        timeout=datetime.timedelta(seconds=60),
      )
      site_a.wait_until_succeeds(
        "test \"$(systemctl show -p ActiveState --value miro-agent.service)\" = inactive"
      )
      assert site_a.succeed("cat /etc/miro-release").strip() == "v2"
      assert site_a.succeed("readlink -f /run/current-system").strip() == site_a_v2

      # 10. Courier returns updated signed status to hub; verify both rejections are recorded on hub.
      site_a.copy_from_machine("/var/lib/miro/transfer/status-out", "courier/status-2")
      status2_host_dir = out_root / "courier" / "status-2" / "status-out"
      hub.copy_from_host(str(status2_host_dir), "/var/lib/miro-hub/status-in/site-a-2")
      hub.succeed(
        f"miro import-status --state {hub_state} --site-keys-dir {dev_keys} /var/lib/miro-hub/status-in/site-a-2"
      )

      status_json = json.loads(hub.succeed(f"miro status --state {hub_state} --json"))
      actual = status_json["sites"]["site-a"]["actual"]
      assert actual["last_applied_sequence"] == 1, actual
      assert actual["current_system"] == site_a_v2, actual
      assert actual["current_model_sha256"] == model_sha256, actual
      assert actual["health"]["healthy"] is True, actual
      assert actual["current_generation"] >= 1, actual
      events = actual["rollout_events"]
      assert len(events) == 3, events
      assert events[0]["outcome"] == "applied", events
      assert events[1]["outcome"] == "rejected" and "invalid signature" in events[1]["reason"], events
      assert events[2]["outcome"] == "rejected" and "replayed or stale sequence" in events[2]["reason"], events

      # 11. Hub must reject a tampered status bundle without overwriting valid hub state.
      hub.succeed(
        "cp -r /var/lib/miro-hub/status-in/site-a-2 /var/lib/miro-hub/status-in/site-a-tampered && "
        "jq '.health.message = \"forged\" | .last_applied_sequence = 99' "
        "/var/lib/miro-hub/status-in/site-a-2/status.json > /var/lib/miro-hub/status-in/site-a-tampered/status.json"
      )
      hub.fail(
        f"miro import-status --state {hub_state} --site-keys-dir {dev_keys} /var/lib/miro-hub/status-in/site-a-tampered"
      )
      after_tamper = json.loads(hub.succeed(f"miro status --state {hub_state} --json"))
      actual_after_tamper = after_tamper["sites"]["site-a"]["actual"]
      assert actual_after_tamper["last_applied_sequence"] == 1, actual_after_tamper
      assert actual_after_tamper["health"]["message"] == "ok", actual_after_tamper

      # 12. Hub exports signed seq=2 targeting broken v3; courier delivers it to site-a.
      hub.succeed(
        f"miro export --state {hub_state} --system {site_a_v3_broken} "
        f"--hub-key {hub_key} --nix-key {nix_key} "
        f"site-a /var/lib/miro-hub/outbound/site-a-seq-0002"
      )
      hub.copy_from_machine("/var/lib/miro-hub/outbound/site-a-seq-0002", "courier/outbound-2")
      bundle2_host_dir = out_root / "courier" / "outbound-2" / "site-a-seq-0002"
      assert (bundle2_host_dir / "manifest.json").is_file()
      assert (bundle2_host_dir / "manifest.sig").is_file()

      site_a.copy_from_host(str(bundle2_host_dir), "/var/lib/miro/transfer/.seq2-staging")
      site_a.succeed("mv /var/lib/miro/transfer/.seq2-staging /var/lib/miro/transfer/inbound/site-a-seq-0002")
      shutil.rmtree(out_root / "courier" / "outbound-2")

      # 13. Wait for miro-agent to observe broken v3 health failure, roll back to v2, and emit signed status.
      site_a.wait_until_succeeds(
        "test \"$(jq '.rollout_events | length' /var/lib/miro/transfer/status-out/status.json)\" -eq 4",
        timeout=datetime.timedelta(seconds=180),
      )
      site_a.wait_until_succeeds(
        "test \"$(systemctl show -p ActiveState --value miro-agent.service)\" = inactive",
        timeout=datetime.timedelta(seconds=60),
      )
      assert site_a.succeed("cat /etc/miro-release").strip() == "v2"
      assert site_a.succeed("readlink -f /run/current-system").strip() == site_a_v2
      site_a.wait_for_open_port(8080)
      site_a.wait_until_succeeds("curl -fsS http://127.0.0.1:8080/health")
      rb_resp = site_a.succeed(
        f"curl -fsS -H 'Content-Type: application/json' -d '{payload}' http://127.0.0.1:8080/v1/chat/completions"
      )
      rb_completion = json.loads(rb_resp)["choices"][0]["message"]["content"].strip()
      assert len(rb_completion) > 0, f"expected non-empty completion after rollback, got {rb_resp}"

      # 14. Re-triggering miro-agent.service while broken seq=2 stays in inbound/ must not flap.
      site_a.succeed("systemctl start miro-agent.service")
      site_a.wait_until_succeeds(
        "test \"$(systemctl show -p ActiveState --value miro-agent.service)\" = inactive",
        timeout=datetime.timedelta(seconds=30),
      )
      assert site_a.succeed("cat /etc/miro-release").strip() == "v2"
      assert site_a.succeed("readlink -f /run/current-system").strip() == site_a_v2
      event_count = int(site_a.succeed("jq '.rollout_events | length' /var/lib/miro/transfer/status-out/status.json").strip())
      assert event_count == 4, f"expected no-flap rerun to keep 4 rollout events, got {event_count}"

      # 15. Courier returns rollback status to hub; verify hub clears pending and displays rollback reason.
      site_a.copy_from_machine("/var/lib/miro/transfer/status-out", "courier/status-3")
      status3_host_dir = out_root / "courier" / "status-3" / "status-out"
      hub.copy_from_host(str(status3_host_dir), "/var/lib/miro-hub/status-in/site-a-3")
      hub.succeed(
        f"miro import-status --state {hub_state} --site-keys-dir {dev_keys} /var/lib/miro-hub/status-in/site-a-3"
      )

      rb_status_text = hub.succeed(f"miro status --state {hub_state}")
      print(rb_status_text)
      assert f"desired: seq=2 system={site_a_v3_broken}" in rb_status_text, rb_status_text
      assert "actual:  seq=1" in rb_status_text, rb_status_text
      assert f"system={site_a_v2} model={model_sha256} health=healthy (ok)" in rb_status_text, rb_status_text
      assert "rollout: seq=2 rolled_back (" in rb_status_text, rb_status_text
      assert "health check failed" in rb_status_text, rb_status_text
      assert "pending: none" in rb_status_text, rb_status_text

      rb_status_json = json.loads(hub.succeed(f"miro status --state {hub_state} --json"))
      rb_site = rb_status_json["sites"]["site-a"]
      assert not rb_site.get("pending_bundles"), rb_site
      rb_actual = rb_site["actual"]
      assert rb_actual["last_applied_sequence"] == 1, rb_actual
      assert rb_actual["current_system"] == site_a_v2, rb_actual
      assert rb_actual["health"]["healthy"] is True, rb_actual
      rb_events = rb_actual["rollout_events"]
      assert len(rb_events) == 4, rb_events
      assert rb_events[3]["sequence"] == 2 and rb_events[3]["outcome"] == "rolled_back", rb_events
      assert "health check failed" in rb_events[3]["reason"], rb_events

      # 16. Hub exports signed seq=3 targeting healthy-server v4 with a failing eval suite.
      hub.succeed(
        f"miro export --state {hub_state} --system {site_a_v4_bad_eval} "
        f"--eval {evals_dir}/failing.json "
        f"--hub-key {hub_key} --nix-key {nix_key} "
        f"site-a /var/lib/miro-hub/outbound/site-a-seq-0003"
      )
      hub.copy_from_machine("/var/lib/miro-hub/outbound/site-a-seq-0003", "courier/outbound-3")
      bundle3_host_dir = out_root / "courier" / "outbound-3" / "site-a-seq-0003"
      assert (bundle3_host_dir / "eval" / "failing.json").is_file()

      site_a.copy_from_host(str(bundle3_host_dir), "/var/lib/miro/transfer/.seq3-staging")
      site_a.succeed("mv /var/lib/miro/transfer/.seq3-staging /var/lib/miro/transfer/inbound/site-a-seq-0003")
      shutil.rmtree(out_root / "courier" / "outbound-3")

      # 17. Wait for miro-agent to fail the eval gate, roll back to v2, and emit signed status.
      site_a.wait_until_succeeds(
        "test \"$(jq '.rollout_events | length' /var/lib/miro/transfer/status-out/status.json)\" -eq 5",
        timeout=datetime.timedelta(seconds=180),
      )
      site_a.wait_until_succeeds(
        "test \"$(systemctl show -p ActiveState --value miro-agent.service)\" = inactive",
        timeout=datetime.timedelta(seconds=60),
      )
      assert site_a.succeed("cat /etc/miro-release").strip() == "v2"
      assert site_a.succeed("readlink -f /run/current-system").strip() == site_a_v2
      site_a.wait_for_open_port(8080)
      site_a.wait_until_succeeds("curl -fsS http://127.0.0.1:8080/health")
      ev_rb_resp = site_a.succeed(
        f"curl -fsS -H 'Content-Type: application/json' -d '{payload}' http://127.0.0.1:8080/v1/chat/completions"
      )
      assert len(json.loads(ev_rb_resp)["choices"][0]["message"]["content"].strip()) > 0, ev_rb_resp

      # 18. Re-triggering miro-agent.service with seq=3 still in inbound/ must not flap.
      site_a.succeed("systemctl start miro-agent.service")
      site_a.wait_until_succeeds(
        "test \"$(systemctl show -p ActiveState --value miro-agent.service)\" = inactive",
        timeout=datetime.timedelta(seconds=30),
      )
      assert site_a.succeed("cat /etc/miro-release").strip() == "v2"
      assert site_a.succeed("readlink -f /run/current-system").strip() == site_a_v2
      event_count_after_eval = int(
        site_a.succeed("jq '.rollout_events | length' /var/lib/miro/transfer/status-out/status.json").strip()
      )
      assert event_count_after_eval == 5, f"expected 5 rollout events, got {event_count_after_eval}"

      # 19. Courier returns eval-rollback status to hub; verify hub displays eval failure and rollback reason.
      site_a.copy_from_machine("/var/lib/miro/transfer/status-out", "courier/status-4")
      status4_host_dir = out_root / "courier" / "status-4" / "status-out"
      hub.copy_from_host(str(status4_host_dir), "/var/lib/miro-hub/status-in/site-a-4")
      hub.succeed(
        f"miro import-status --state {hub_state} --site-keys-dir {dev_keys} /var/lib/miro-hub/status-in/site-a-4"
      )

      ev_status_text = hub.succeed(f"miro status --state {hub_state}")
      print(ev_status_text)
      assert f"desired: seq=3 system={site_a_v4_bad_eval}" in ev_status_text, ev_status_text
      assert "actual:  seq=1" in ev_status_text, ev_status_text
      assert f"system={site_a_v2} model={model_sha256} health=healthy (ok)" in ev_status_text, ev_status_text
      assert "eval:    failing-gate failed (0/1, threshold=100%)" in ev_status_text, ev_status_text
      assert "rollout: seq=3 rolled_back (eval gate failed:" in ev_status_text, ev_status_text
      assert "pending: none" in ev_status_text, ev_status_text

      ev_status_json = json.loads(hub.succeed(f"miro status --state {hub_state} --json"))
      ev_site = ev_status_json["sites"]["site-a"]
      assert not ev_site.get("pending_bundles"), ev_site
      ev_actual = ev_site["actual"]
      assert ev_actual["last_applied_sequence"] == 1, ev_actual
      assert ev_actual["current_system"] == site_a_v2, ev_actual
      assert ev_actual["health"]["healthy"] is True, ev_actual
      assert ev_actual["eval_result"]["suite"] == "failing-gate", ev_actual
      assert ev_actual["eval_result"]["passed"] is False, ev_actual
      assert len(ev_actual["rollout_events"]) == 5, ev_actual
      assert ev_actual["rollout_events"][4]["sequence"] == 3, ev_actual
      assert ev_actual["rollout_events"][4]["outcome"] == "rolled_back", ev_actual
      assert "eval gate failed" in ev_actual["rollout_events"][4]["reason"], ev_actual

      # 20. Verify the live-reloading miro serve dashboard and /api/status reflect rollback history and cleared pending.
      dash_final = hub.succeed("curl -fsS http://127.0.0.1:8090/")
      assert 'data-site="site-a"' in dash_final, dash_final
      assert "Rolled Back" in dash_final, dash_final
      assert "Healthy" in dash_final, dash_final
      assert site_a_v2 in dash_final, dash_final
      assert site_a_v4_bad_eval in dash_final, dash_final
      assert "failing-gate" in dash_final, dash_final
      assert "eval gate failed:" in dash_final, dash_final
      assert "health check failed" in dash_final, dash_final
      assert "replayed or stale sequence" in dash_final, dash_final
      assert "Pending Bundles (Awaiting Status)" not in dash_final, dash_final

      api_json = json.loads(hub.succeed("curl -fsS http://127.0.0.1:8090/api/status"))
      assert api_json == ev_status_json, f"mismatch between /api/status and miro status --json: {api_json}"
      hub.succeed("systemctl stop miro-serve")
    '';
}
