// Lite+ microphone audio to the ground (stock fmt 3, G.726LE 24 kbit/s).
#pragma once
// Ground cmd 0x2b: chn/en. Starts/stops the capture+send thread.
// No-op on units without a microphone (Lite, AR9311).
void audio_set_enabled(int chn, int en);
