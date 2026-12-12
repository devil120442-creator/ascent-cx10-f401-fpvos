#!/usr/bin/env python3
"""Generate the GM8827C init-table block in gm8827c.c from stock evidence.

Source of truth: ../../board-401/gm8827c-init.json
(decoded from CX10 stock 18.21.17 libmpp_service.so, mipi_bridge_creat
vtable init method at 0x16f9a0, table at .rodata 0x2c8190).

Do NOT hand-edit the generated block in gm8827c.c: re-run this script.
It validates the JSON (detect value, pre-sequence, 15-entry table,
post-sequence) and rewrites only the text between the
  /* BEGIN GENERATED GM8827C INIT TABLE ... */
  /* END GENERATED GM8827C INIT TABLE */
markers in gm8827c.c (same directory, or the path given as argv[1]).

Usage:
    python3 gen-gm8827c-table.py [path/to/gm8827c.c]
"""
import json
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
JSON_PATH = HERE / "../../board-401/gm8827c-init.json"
DEFAULT_C = HERE / "gm8827c.c"
BEGIN = "/* BEGIN GENERATED GM8827C INIT TABLE"
END = "/* END GENERATED GM8827C INIT TABLE"


def hx(s):
    return int(s, 16)


def main():
    c_path = Path(sys.argv[1]) if len(sys.argv) > 1 else DEFAULT_C
    data = json.loads(JSON_PATH.read_text())

    # --- validate detect -------------------------------------------------
    det = data["detect"]
    assert hx(det["read_register"]) == 0x0000, det
    assert hx(det["expected_value"]) == 0x4401, det
    assert det["read_length_bytes"] == 2

    # --- validate pre-sequence (reg 0x0002 = 0x0010, then = 0x0000) ------
    pre = data["pre_sequence"]
    assert len(pre) == 2, pre
    pre_pairs = []
    for e in pre:
        b = bytes.fromhex(e["write_bytes_hex"])
        assert len(b) == 4, e
        pre_pairs.append((b[0] << 8 | b[1], b[2] << 8 | b[3]))
    assert pre_pairs == [(0x0002, 0x0010), (0x0002, 0x0000)], pre_pairs

    # --- validate the 15-entry init table --------------------------------
    table = data["init_table"]
    assert len(table) == 15, f"expected 15 entries, got {len(table)}"
    assert data["init_table_wire_format"].startswith(
        "Each entry is written as 4 bytes big-endian"), data["init_table_wire_format"]
    rows = [(hx(e["reg"]), hx(e["val"])) for e in table]
    assert all(0 <= r <= 0xFFFF and 0 <= v <= 0xFFFF for r, v in rows)

    # --- validate post-sequence (final 2-byte write 00 08) ---------------
    post = data["post_sequence"]
    assert len(post) == 1, post
    post_bytes = bytes.fromhex(post[0]["write_bytes_hex"])
    assert post_bytes == bytes([0x00, 0x08]), post_bytes

    # --- emit C ----------------------------------------------------------
    lines = [BEGIN + " (do not hand-edit; run gen-gm8827c-table.py) */"]
    lines.append("/* Detect: read reg 0x0000 (2 bytes, big-endian) must return 0x4401. */")
    lines.append("#define GM8827C_DETECT_REG\t\t0x0000")
    lines.append("#define GM8827C_DETECT_VALUE\t\t0x4401")
    lines.append("")
    lines.append("/* Pre-sequence: reg 0x0002 = 0x0010, then = 0x0000. */")
    lines.append("static const struct gm8827c_reg gm8827c_pre_sequence[] = {")
    for reg, val in pre_pairs:
        lines.append(f"\t{{ 0x{reg:04x}, 0x{val:04x} }},")
    lines.append("};")
    lines.append("")
    lines.append("/* Init table: 15 entries, each written then read back and compared. */")
    lines.append("#define GM8827C_INIT_TABLE_SIZE\t\tARRAY_SIZE(gm8827c_init_table)")
    lines.append("static const struct gm8827c_reg gm8827c_init_table[] = {")
    for i, (reg, val) in enumerate(rows):
        lines.append(f"\t{{ 0x{reg:04x}, 0x{val:04x} }},\t/* {i:2d} */")
    lines.append("};")
    lines.append("")
    lines.append("/* Post-sequence: final 2-byte I2C write 00 08 (meaning not decoded). */")
    lines.append("static const u8 gm8827c_post_sequence[] = { 0x00, 0x08 };")
    lines.append(END + " */")
    block = "\n".join(lines) + "\n"

    text = c_path.read_text()
    start = text.index(BEGIN)
    end = text.index(END) + len(END) + len(" */")
    # Keep a trailing newline after the end marker line.
    if text[end:end + 1] == "\n":
        end += 1
    c_path.write_text(text[:start] + block + text[end:])

    print(f"gm8827c-init.json -> {c_path.name}: "
          f"detect 0x4401, pre {len(pre_pairs)}, table {len(rows)}, "
          f"post {post_bytes.hex()}")
    for i, (reg, val) in enumerate(rows):
        print(f"  [{i:2d}] reg 0x{reg:04x} = 0x{val:04x}")


if __name__ == "__main__":
    main()
