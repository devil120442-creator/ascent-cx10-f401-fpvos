package com.cx10.usbstream;

import java.util.List;

/**
 * CDC-NCM NTB16 framing (USB CDC NCM 1.0, section 3), pure Java so it
 * can be host-tested. The CX10 gadget is the Linux f_ncm function:
 * NTB16 by default, no CRC, datagram/NDP alignment divisor 4
 * remainder 0, dwNtbInMaxSize 16384, dwNtbOutMaxSize 16384.
 *
 * TX builds one datagram per NTB (our traffic is ARP/ACK/GET, all
 * small). RX parses the full NDP chain and any number of datagrams,
 * because the gadget may aggregate or pad the transfer; only
 * wBlockLength bytes are meaningful, the rest is padding.
 */
public final class Ncm {

    private Ncm() { }

    public static int le16(byte[] b, int off) {
        return (b[off] & 0xff) | ((b[off + 1] & 0xff) << 8);
    }

    public static void putLe16(byte[] b, int off, int v) {
        b[off] = (byte) v;
        b[off + 1] = (byte) (v >> 8);
    }

    private static boolean sig(byte[] b, int off, char a, char c, char d, char e) {
        return b[off] == (byte) a && b[off + 1] == (byte) c
                && b[off + 2] == (byte) d && b[off + 3] == (byte) e;
    }

    /**
     * Wrap one Ethernet frame in an NTB16.
     * Layout: NTH16 (12) | datagram at 12 | pad to 4 | NDP16 (16).
     * Datagram index 12 satisfies divisor 4 / remainder 0.
     */
    public static byte[] buildNtb(byte[] ethFrame, int sequence) {
        int ndpIndex = 12 + ethFrame.length;
        ndpIndex = (ndpIndex + 3) & ~3;
        int blockLength = ndpIndex + 16;
        byte[] ntb = new byte[blockLength];
        // NTH16
        ntb[0] = 'N'; ntb[1] = 'C'; ntb[2] = 'M'; ntb[3] = 'H';
        putLe16(ntb, 4, 12);                    // wHeaderLength
        putLe16(ntb, 6, sequence & 0xffff);     // wSequence
        putLe16(ntb, 8, blockLength);           // wBlockLength
        putLe16(ntb, 10, ndpIndex);             // wNdpIndex
        // Datagram
        System.arraycopy(ethFrame, 0, ntb, 12, ethFrame.length);
        // NDP16, no CRC
        ntb[ndpIndex] = 'N'; ntb[ndpIndex + 1] = 'C';
        ntb[ndpIndex + 2] = 'M'; ntb[ndpIndex + 3] = '0';
        putLe16(ntb, ndpIndex + 4, 16);         // wLength
        putLe16(ntb, ndpIndex + 6, 0);          // wNextNdpIndex
        putLe16(ntb, ndpIndex + 8, 12);         // wDatagramIndex
        putLe16(ntb, ndpIndex + 10, ethFrame.length);
        putLe16(ntb, ndpIndex + 12, 0);         // terminator
        putLe16(ntb, ndpIndex + 14, 0);
        return ntb;
    }

    /**
     * Parse one NTB16 transfer, appending each datagram (Ethernet
     * frame, copied) to out. Returns the datagram count, or -1 if
     * the transfer is not a well-formed NTB16. A malformed NTB is
     * dropped whole; the next transfer resynchronises by itself
     * because USB bulk transfers are message boundaries here.
     */
    public static int parseNtb(byte[] buf, int len, List<byte[]> out) {
        if (len < 12 + 16 || !sig(buf, 0, 'N', 'C', 'M', 'H')) {
            return -1;
        }
        int headerLength = le16(buf, 4);
        int blockLength = le16(buf, 8);
        if (headerLength < 12) {
            return -1;
        }
        if (blockLength == 0) {
            blockLength = len; // NTB fills the whole transfer
        }
        if (blockLength > len || blockLength < headerLength) {
            return -1;
        }
        int ndpIndex = le16(buf, 10);
        int count = 0;
        int guard = 0;
        while (ndpIndex != 0) {
            if (++guard > 8 || ndpIndex + 16 > blockLength) {
                return -1;
            }
            boolean crc;
            if (sig(buf, ndpIndex, 'N', 'C', 'M', '0')) {
                crc = false;
            } else if (sig(buf, ndpIndex, 'N', 'C', 'M', '1')) {
                crc = true;
            } else {
                return -1;
            }
            int ndpLength = le16(buf, ndpIndex + 4);
            int nextNdp = le16(buf, ndpIndex + 6);
            if (ndpLength < 16 || ndpIndex + ndpLength > blockLength) {
                return -1;
            }
            for (int e = ndpIndex + 8; e + 4 <= ndpIndex + ndpLength; e += 4) {
                int index = le16(buf, e);
                int dlen = le16(buf, e + 2);
                if (index == 0 && dlen == 0) {
                    break; // terminator
                }
                if (dlen == 0 || index + dlen > blockLength) {
                    return -1;
                }
                int frameLen = crc ? dlen - 4 : dlen;
                if (frameLen < 14) {
                    return -1;
                }
                byte[] frame = new byte[frameLen];
                System.arraycopy(buf, index, frame, 0, frameLen);
                out.add(frame);
                count++;
            }
            ndpIndex = nextNdp;
        }
        return count;
    }
}
