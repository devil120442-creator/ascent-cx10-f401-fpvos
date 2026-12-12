#!/usr/bin/env python3
"""Derive the F401 board radio.json from the stock CX10 bb_config_gnd.json.

Upstream rule (br-external/board/ascent-vrx/radio.md): the board radio.json
is the stock bb_config_gnd.json with values unchanged and only whitespace
normalized. This script enforces that rule and fails closed:

  1. The stock file's SHA-256 must match the expected CX10 hash.
     Default is the 18.21.10 goggles file recorded in radio-comparison.json;
     pass --expected-sha256 for the 18.21.17 file once it is extracted.
  2. The set of paths that differ from the upstream VRX radio.json must
     match exactly the config_changed_paths recorded in
     radio-comparison.json. Any extra or missing difference stops the run,
     so a wrong stock file (or a hand-edited one) cannot silently become
     the board configuration. Use --force only with a written reason.
  3. Output is written with normalized whitespace (indent 1, like the
     upstream board radio.json files), values untouched.

Usage:
  python3 derive_radio_json.py --stock-bb-config bb_config_gnd.json \
      --out ../radio.json
  python3 derive_radio_json.py --self-test   # no stock file needed
"""
import argparse
import copy
import hashlib
import json
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
BOARD = HERE.parent
DEFAULT_EXPECTED_SHA256 = "c3c9ebf70b84154ae27fe9c729e4a54df26fa693f0fbb7384e92e47cedea6f01"
DEFAULT_VRX_RADIO = Path.home() / "workspace/fpvOS-upstream/br-external/board/ascent-vrx/radio.json"
DEFAULT_COMPARISON = Path.home() / "workspace/ascent-cx10-f401-fpvos/downloads/extracted/radio-comparison.json"


def diff_paths(a, b, prefix=""):
    """Paths where two JSON values differ. Dict keys are walked; lists and
    scalars compare as whole values at their parent path."""
    out = []
    if isinstance(a, dict) and isinstance(b, dict):
        for key in sorted(set(a) | set(b)):
            p = f"{prefix}/{key}"
            if key not in a or key not in b:
                out.append(p)
            else:
                out.extend(diff_paths(a[key], b[key], p))
    elif a != b:
        out.append(prefix or "/")
    return sorted(out)


def derive(stock_bytes, vrx, expected_paths, expected_sha256, force=False):
    actual_sha = hashlib.sha256(stock_bytes).hexdigest()
    if actual_sha != expected_sha256:
        raise ValueError(
            f"stock bb_config SHA-256 mismatch: got {actual_sha}, "
            f"expected {expected_sha256}")
    stock = json.loads(stock_bytes)
    changed = diff_paths(stock, vrx)
    missing = sorted(set(expected_paths) - set(changed))
    extra = sorted(set(changed) - set(expected_paths))
    if (missing or extra) and not force:
        detail = []
        if missing:
            detail.append(f"expected differences not found: {missing}")
        if extra:
            detail.append(f"unexpected differences: {extra}")
        raise ValueError("; ".join(detail))
    return stock, changed, missing, extra


def normalize(config):
    return json.dumps(config, indent=1, ensure_ascii=False) + "\n"


def self_test():
    vrx = json.loads(DEFAULT_VRX_RADIO.read_text())
    comparison = json.loads(DEFAULT_COMPARISON.read_text())
    expected = comparison["config_changed_paths"]
    # Synthetic CX10 file: copy VRX and mutate only listed paths.
    synth = copy.deepcopy(vrx)
    synth["baseband"]["basic"]["power"]["pwr_range"] = [9, 23]
    synth["baseband"]["basic"]["power"]["auto_init"] = 14
    synth["baseband"]["basic"]["power"]["manu_init"] = 14
    synth["baseband"]["basic"]["power"]["auto_reset"] = 14
    synth["baseband"]["basic"]["power"]["manu_reset"] = 14
    synth["baseband"]["basic"]["power"]["pwr_auto"] = "manu"
    synth["baseband"]["basic"]["power"]["link_auto"] = "manu"
    synth["baseband"]["basic"]["power"]["pwr_init"] = 14
    synth["baseband"]["power_calibration"]["default"]["closeloop"]["10dbm"] = ["28", "2F", "28", "2F"]
    synth["sync_config"]["enable"] = 1
    synth["uart1_config"]["baudrate"] = 115200
    synth["uart1_config"]["parity"] = 0
    synth["uart1_config"]["stop_bit"] = 1
    synth["uart1_config"]["bb_port_cfg"] = 1
    synth["uart2_config"]["at_mode"] = 1
    synth["baseband"]["basic"]["dev"]["mcs"]["slot"]["init"] = -1
    synth["baseband"]["basic"]["para"]["br"]["tx"]["tx_mode"] = "2TX"
    for dbm in range(9, 37):
        synth["baseband"]["power_calibration"]["default"]["closeloop"][f"{dbm}dbm"] = ["20", "20", "20", "20"]
    # The synthetic file only mutates a subset of the recorded paths, so
    # the check must report the remaining expected paths as missing.
    blob = normalize(synth).encode()
    sha = hashlib.sha256(blob).hexdigest()
    try:
        derive(blob, vrx, expected, sha)
    except ValueError as exc:
        print(f"self-test 1 OK: subset mutation correctly rejected ({str(exc)[:80]}...)")
    else:
        raise AssertionError("self-test 1: subset mutation was not rejected")
    # Now mutate every recorded path that exists in the VRX file, so the
    # diff set is a subset of expected; force-accept to test the writer.
    for path in expected:
        parts = [p for p in path.split("/") if p]
        node = synth
        for part in parts[:-1]:
            node = node.get(part) if isinstance(node, dict) else None
            if node is None:
                break
        if isinstance(node, dict) and parts[-1] in node:
            node[parts[-1]] = "f401-test-value"
    blob = normalize(synth).encode()
    sha = hashlib.sha256(blob).hexdigest()
    out, changed, missing, extra = derive(blob, vrx, expected, sha, force=True)
    assert json.loads(normalize(out)) == json.loads(blob), "round-trip changed values"
    assert set(changed) <= set(expected), f"changed paths escaped the list: {set(changed) - set(expected)}"
    print(f"self-test 2 OK: {len(changed)} changed paths, all within the recorded list")
    # An unlisted mutation must be caught.
    bad = copy.deepcopy(vrx)
    bad["baseband"]["basic"]["channel"]["init_chan"] = 99
    blob = normalize(bad).encode()
    try:
        derive(blob, vrx, expected, hashlib.sha256(blob).hexdigest())
    except ValueError as exc:
        assert "unexpected differences" in str(exc)
        print("self-test 3 OK: unlisted mutation correctly rejected")
    else:
        raise AssertionError("self-test 3: unlisted mutation was not rejected")
    print("derive_radio_json self-test OK")
    return 0


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--stock-bb-config", type=Path, help="CX10 stock bb_config_gnd.json")
    ap.add_argument("--vrx-radio", type=Path, default=DEFAULT_VRX_RADIO)
    ap.add_argument("--comparison", type=Path, default=DEFAULT_COMPARISON)
    ap.add_argument("--expected-sha256", default=DEFAULT_EXPECTED_SHA256)
    ap.add_argument("--out", type=Path, default=BOARD / "radio.json")
    ap.add_argument("--force", action="store_true", help="accept a diff-set mismatch (record why)")
    ap.add_argument("--self-test", action="store_true")
    args = ap.parse_args()
    if args.self_test:
        return self_test()
    if not args.stock_bb_config:
        ap.error("--stock-bb-config is required (or use --self-test)")
    stock_bytes = args.stock_bb_config.read_bytes()
    vrx = json.loads(args.vrx_radio.read_text())
    expected = json.loads(args.comparison.read_text())["config_changed_paths"]
    out, changed, missing, extra = derive(
        stock_bytes, vrx, expected, args.expected_sha256, force=args.force)
    args.out.write_text(normalize(out))
    print(f"wrote {args.out} ({len(changed)} changed paths vs VRX radio.json)")
    if missing:
        print(f"WARNING (forced): expected differences not found: {missing}")
    if extra:
        print(f"WARNING (forced): unexpected differences: {extra}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
