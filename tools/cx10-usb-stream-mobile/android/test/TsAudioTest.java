import com.cx10.usbstream.AdtsParser;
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

        if (failures > 0) {
            System.out.println(failures + " FAILURES");
            System.exit(1);
        }
        System.out.println("TsAudioTest all PASS");
    }
}
