# PR 1: Gnd401 front-panel keys (gehee/kestrel-gnd, base next 8df3167)
Title: Add Gnd401 (Ascent Goggles CX10) front-panel keys
Branch: cx10-gnd401-panel
Patch: 0001-gnd401-panel.patch (3 files, +115/-9)

Body:
The Caddx Ascent Goggles (CX10, board 401) has eight keys on one ADC
ladder on I2C-1, address 0x54 register 0 - not the VRX's I2C-3. The
stock table is Rec 400, Back 600, Up 800, Left 1000, Right 1200,
Ok 1400, Down 1600, Link (MATCH/pairing) 1800 mV, +-89 mV window.
Note the VRX table differs: its 1800 mV entry is Back and it has no
600 mV entry, so reusing it swaps Back and Link on this board.
There is no GPIO match key (GPIO2 is VRX-only); the beeper is the
same BoxBeeper as the Gnd485.

Also retries opening the ADC node every 200 ms: /dev/i2c-1 can
register after kestrel-gnd starts (deferred probe), and a one-shot
open failure used to kill every front-panel key for the session.

Hardware-verified on a CX10 (keys incl. pairing and REC). Host test
ascent_panel_test extended with the Gnd401 table and passes.

# PR 2: Font bake icon codes (gehee/kestrel-gnd, base next 8df3167)
Title: ui_font_bake: only E000-E002 are icons, not every code >= E000
Branch: fix-font-bake-icon-codes
Patch: 0002-font-bake-icon-codes.patch (1 file, +6/-2)

Body:
ui_font_bake.py tested `code >= 0xE000` to decide a glyph is an icon.
That also matches fullwidth punctuation (U+FF08..U+FF1F) and any
other glyph above the private-use area: once such a glyph is added
to the bake list it is rendered as the icon bitmap with icon advance
(we hit this baking a CJK subset: "ENTER:..." with a fullwidth colon
came out as two icon glyphs). Test membership in the exact icon set
(0xE000, 0xE001, 0xE002) instead. No output change for the current
glyph list.
