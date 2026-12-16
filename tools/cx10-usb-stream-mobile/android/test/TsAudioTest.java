import com.cx10.usbstream.AdtsParser;
import com.cx10.usbstream.AnnexBParser;
import com.cx10.usbstream.TSDemuxer;

import java.io.ByteArrayOutputStream;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/** Host test: TS demux + ADTS parse for r83 /stream.ts audio. */
public class TsAudioTest {
    static int failures = 0;

    static void check(String name, boolean ok) {
        System.out.println((ok ? "PASS " : "FAIL ") + name);
        if (!ok) failures++;
    }

    /** One 188-byte TS packet; payload padded with adaptation stuffing. */
    static byte[] tsPacket(int pid, boolean pusi, byte[] payload) {
        byte[] pkt = new byte[188];
        Arrays.fill(pkt, (byte) 0xff);
        pkt[0] = 0x47;
        pkt[1] = (byte) ((pusi ? 0x40 : 0) | ((pid >> 8) & 0x1f));
        pkt[2] = (byte) pid;
        int room = 184;
        if (payload.length == room) {
            pkt[3] = 0x10; // payload only
            System.arraycopy(payload, 0, pkt, 4, room);
        } else {
            pkt[3] = 0x30; // adaptation + payload
            int stuffing = room - payload.length - 1;
            pkt[4] = (byte) stuffing;
            if (stuffing > 0) pkt[5] = 0; // flags
            System.arraycopy(payload, 0, pkt, 5 + stuffing, payload.length);
        }
        return pkt;
    }

    /** PES header (14 bytes: 9 + 5 PTS) + payload. */
    static byte[] pes(int streamId, byte[] payload) {
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        o.write(0); o.write(0); o.write(1); o.write(streamId);
        o.write(0); o.write(0);          // PES length (0 = unbounded, video)
        o.write(0x80); o.write(0x80);    // flags: PTS present
        o.write(5);                      // header data length
        o.write(0x21); o.write(0); o.write(0); o.write(0); o.write(0); // PTS
        o.write(payload, 0, payload.length);
        return o.toByteArray();
    }

    /** ADTS frame, AAC-LC 8 kHz mono, given raw payload. */
    static byte[] adts(byte[] raw, boolean protectionAbsent) {
        int header = protectionAbsent ? 7 : 9;
        int frameLength = header + raw.length;
        byte[] f = new byte[frameLength];
        f[0] = (byte) 0xff;
        f[1] = (byte) (0xf0 | (protectionAbsent ? 1 : 0));
        // profile=1 (LC) <<6 | rateIndex=11 (8kHz) <<2 | chan high bit 0
        f[2] = (byte) ((1 << 6) | (11 << 2));
        // chan low bits=01 <<6 | frameLength high 2 bits
        f[3] = (byte) ((1 << 6) | ((frameLength >> 11) & 0x3));
        f[4] = (byte) ((frameLength >> 3) & 0xff);
        f[5] = (byte) (((frameLength & 0x7) << 5) | 0x1f);
        f[6] = (byte) 0xfc;
        System.arraycopy(raw, 0, f, header, raw.length);
        return f;
    }

    public static void main(String[] args) throws Exception {
        final ByteArrayOutputStream video = new ByteArrayOutputStream();
        final ByteArrayOutputStream audio = new ByteArrayOutputStream();
        TSDemuxer demux = new TSDemuxer(new TSDemuxer.Listener() {
            public void onVideoData(byte[] d, int off, int len) {
                video.write(d, off, len);
            }
            public void onAudioData(byte[] d, int off, int len) {
                audio.write(d, off, len);
            }
        });

        byte[] videoPayload = new byte[300];
        for (int i = 0; i < videoPayload.length; i++) videoPayload[i] = (byte) i;
        byte[] pesVideo = pes(0xe0, videoPayload); // 314 bytes, 2 packets
        byte[] adts1 = adts(new byte[]{1, 2, 3, 4, 5}, true);
        byte[] adts2 = adts(new byte[]{6, 7, 8}, false); // CRC header
        ByteArrayOutputStream audioPayload = new ByteArrayOutputStream();
        audioPayload.write(adts1);
        audioPayload.write(adts2);
        byte[] pesAudio = pes(0xc0, audioPayload.toByteArray());

        ByteArrayOutputStream stream = new ByteArrayOutputStream();
        stream.write(new byte[]{9, 9, 9});                    // garbage resync
        stream.write(tsPacket(0x0000, true, new byte[]{0, 1, 2})); // PAT
        stream.write(tsPacket(0x100, true,
                Arrays.copyOfRange(pesVideo, 0, 184)));
        stream.write(tsPacket(0x101, true, pesAudio));
        stream.write(tsPacket(0x100, false,
                Arrays.copyOfRange(pesVideo, 184, pesVideo.length)));
        byte[] data = stream.toByteArray();

        // Awkward 13-byte chunks cross every packet/PES boundary.
        for (int i = 0; i < data.length; i += 13) {
            demux.feed(data, i, Math.min(13, data.length - i));
        }
        check("video payload reassembled",
                Arrays.equals(video.toByteArray(), videoPayload));
        check("audio payload reassembled",
                Arrays.equals(audio.toByteArray(), audioPayload.toByteArray()));
        check("packet counts", demux.videoPackets == 2
                && demux.audioPackets == 1);
        check("garbage resync counted", demux.resyncDrops == 3);

        // ADTS: split frames, garbage, CRC header, csd-0.
        final List<byte[]> frames = new ArrayList<>();
        final List<String> formats = new ArrayList<>();
        AdtsParser parser = new AdtsParser(new AdtsParser.Listener() {
            public void onAudioFrame(byte[] d, int rate, int ch, byte[] csd0) {
                frames.add(d);
                formats.add(rate + "Hz ch" + ch + " csd="
                        + String.format("%02x%02x", csd0[0], csd0[1]));
            }
        });
        ByteArrayOutputStream a = new ByteArrayOutputStream();
        a.write(new byte[]{0x12, 0x34});
        a.write(adts1);
        a.write(adts2);
        byte[] ad = a.toByteArray();
        for (int i = 0; i < ad.length; i += 3) {
            parser.feed(ad, i, Math.min(3, ad.length - i));
        }
        check("2 ADTS frames", frames.size() == 2 && parser.frames == 2);
        check("frame 1 raw payload",
                Arrays.equals(frames.get(0), new byte[]{1, 2, 3, 4, 5}));
        check("frame 2 raw payload (CRC header stripped)",
                Arrays.equals(frames.get(1), new byte[]{6, 7, 8}));
        check("format 8kHz mono csd 1588",
                formats.get(0).equals("8000Hz ch1 csd=1588"));

        // Truncated tail waits instead of emitting a partial frame.
        parser.feed(adts1, 0, adts1.length - 2);
        check("partial frame held", frames.size() == 2);
        parser.feed(adts1, adts1.length - 2, 2);
        check("completed frame emitted", frames.size() == 3);

        // Coalescing: consecutive same-PID payload in one feed is
        // one listener call, not one call per TS packet (v4 fix
        // for the first-frame freeze: per-packet delivery made
        // the Annex-B parser rescan the pending AU every packet).
        final int[] videoCalls = {0};
        final ByteArrayOutputStream video2 = new ByteArrayOutputStream();
        TSDemuxer demux2 = new TSDemuxer(new TSDemuxer.Listener() {
            public void onVideoData(byte[] d, int off, int len) {
                videoCalls[0]++;
                video2.write(d, off, len);
            }
            public void onAudioData(byte[] d, int off, int len) { }
        });
        ByteArrayOutputStream big = new ByteArrayOutputStream();
        byte[] bigPayload = new byte[184 * 6];
        for (int i = 0; i < bigPayload.length; i++) {
            bigPayload[i] = (byte) (i * 7);
        }
        byte[] bigPes = pes(0xe0, bigPayload);
        for (int i = 0; i < bigPes.length; i += 184) {
            int n = Math.min(184, bigPes.length - i);
            big.write(tsPacket(0x100, i == 0,
                    Arrays.copyOfRange(bigPes, i, i + n)));
        }
        byte[] bigData = big.toByteArray();
        demux2.feed(bigData, 0, bigData.length);
        check("video payload coalesced to one call", videoCalls[0] == 1);
        check("coalesced payload intact",
                Arrays.equals(video2.toByteArray(), bigPayload));

        // TS -> Annex-B chain: three AUs (IDR + 2 dependent) in
        // PES packets must come out as three AUs, first keyframe.
        final List<Boolean> auKeys = new ArrayList<>();
        AnnexBParser annex = new AnnexBParser(new AnnexBParser.Listener() {
            public void onParameterSets(byte[] v, byte[] s, byte[] p) { }
            public void onAccessUnit(byte[] d, boolean key, int tid) {
                auKeys.add(key);
            }
        });
        TSDemuxer demux3 = new TSDemuxer(new TSDemuxer.Listener() {
            public void onVideoData(byte[] d, int off, int len) {
                annex.feed(d, off, len);
            }
            public void onAudioData(byte[] d, int off, int len) { }
        });
        // NAL: start code + 2-byte header (type<<1) + slice flag.
        java.util.function.BiFunction<Integer, Integer, byte[]> nal =
                (type, fill) -> {
                    byte[] n = new byte[4 + 2 + 1 + fill];
                    n[3] = 1;
                    n[4] = (byte) (type << 1);
                    n[6] = (byte) 0x80; // first_slice_segment_in_pic
                    Arrays.fill(n, 7, n.length, (byte) 0x55);
                    return n;
                };
        ByteArrayOutputStream auStream = new ByteArrayOutputStream();
        for (int au = 0; au < 3; au++) {
            ByteArrayOutputStream pesPayload = new ByteArrayOutputStream();
            if (au == 0) {
                pesPayload.write(nal.apply(32, 4));  // VPS
                pesPayload.write(nal.apply(33, 4));  // SPS
                pesPayload.write(nal.apply(34, 4));  // PPS
                pesPayload.write(nal.apply(19, 400)); // IDR
            } else {
                pesPayload.write(nal.apply(1, 200));  // trailing
            }
            byte[] p = pes(0xe0, pesPayload.toByteArray());
            for (int i = 0; i < p.length; i += 184) {
                int n = Math.min(184, p.length - i);
                auStream.write(tsPacket(0x100, i == 0,
                        Arrays.copyOfRange(p, i, i + n)));
            }
        }
        byte[] auData = auStream.toByteArray();
        for (int i = 0; i < auData.length; i += 1460) {
            demux3.feed(auData, i, Math.min(1460, auData.length - i));
        }
        annex.flush();
        check("TS chain yields 3 AUs", auKeys.size() == 3);
        check("TS chain first AU keyframe only",
                auKeys.size() == 3 && auKeys.get(0)
                        && !auKeys.get(1) && !auKeys.get(2));

        // resetBuffers (v10 queue overflow): partial TS/ADTS data
        // is dropped but counters survive for the status line /
        // microphone watchdog.
        demux3.feed(auData, 0, 100); // partial TS packet held
        long vpBefore = demux3.videoPackets;
        demux3.resetBuffers();
        check("demux resetBuffers keeps counters",
                demux3.videoPackets == vpBefore);
        AdtsParser partial = new AdtsParser(new AdtsParser.Listener() {
            @Override public void onAudioFrame(byte[] d, int r, int c,
                                               byte[] csd) { }
        });
        partial.feed(new byte[] {(byte) 0xff, (byte) 0xf1, 0x4c}, 0, 3);
        partial.resetBuffers();
        check("adts resetBuffers keeps counters", partial.frames == 0);

        if (failures > 0) {
            System.out.println(failures + " FAILURES");
            System.exit(1);
        }
        System.out.println("TsAudioTest all PASS");
    }
}
