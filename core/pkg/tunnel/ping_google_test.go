package tunnel

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func TestDNSQueryAndParseA(t *testing.T) {
	txID := uint16(0x4242)
	q := buildDNSQueryA(txID, "www.google.com")
	if len(q) < 20 {
		t.Fatalf("unexpected query length: %d", len(q))
	}

	// Build a minimal valid DNS response with compressed name pointer 0xC00C
	var resp bytes.Buffer
	resp.Write([]byte{0x42, 0x42, 0x81, 0x80}) // ID, flags
	resp.Write([]byte{0x00, 0x01, 0x00, 0x01}) // QD=1, AN=1
	resp.Write([]byte{0x00, 0x00, 0x00, 0x00}) // NS=0, AR=0
	resp.Write(q[12:])                         // Question
	resp.Write([]byte{0xC0, 0x0C})             // Name pointer to offset 12
	resp.Write([]byte{0x00, 0x01, 0x00, 0x01}) // TYPE=A, CLASS=IN
	resp.Write([]byte{0x00, 0x00, 0x00, 0x3C}) // TTL=60
	resp.Write([]byte{0x00, 0x04})             // RDLENGTH=4
	resp.Write([]byte{142, 250, 74, 46})       // 142.250.74.46

	got := parseDNSResponseA(resp.Bytes(), txID)
	want := net.IPv4(142, 250, 74, 46)
	if !got.Equal(want) {
		t.Fatalf("parseDNSResponseA = %v, want %v", got, want)
	}
}

func TestMemTCPConnHandshakeAndEcho(t *testing.T) {
	srcIP := net.IPv4(172, 112, 224, 10)
	dstIP := net.IPv4(142, 250, 74, 46)
	srcPort := uint16(41234)
	dstPort := uint16(443)

	var tc *memTCPConn
	srvSeq := uint32(90000)

	mt := newMemTunIO(nil)
	defer mt.Close()
	tc = newMemTCPConn(mt, srcIP, dstIP, srcPort, dstPort)

	// Simulate remote peer reading from mt.txCh and replying via tc.onPacket
	go func() {
		buf := make([]byte, 2048)
		for {
			n, err := mt.ReadPacket(buf)
			if err != nil {
				return
			}
			pkt := buf[:n]
			if len(pkt) < 40 || pkt[9] != 6 {
				continue
			}
			cSeq := binary.BigEndian.Uint32(pkt[24:28])
			flags := pkt[33]
			payload := pkt[40:]
			if flags&0x02 != 0 { // SYN -> send SYN+ACK
				reply := buildFakeServerTCP(dstIP, srcIP, dstPort, srcPort, srvSeq, cSeq+1, 0x12, nil)
				srvSeq++
				tc.onPacket(reply)
			} else if len(payload) > 0 { // PSH+ACK -> ACK + echo HTTP
				ack := buildFakeServerTCP(dstIP, srcIP, dstPort, srcPort, srvSeq, cSeq+uint32(len(payload)), 0x10, nil)
				tc.onPacket(ack)
				httpResp := []byte("HTTP/1.1 204 No Content\r\n\r\n")
				data := buildFakeServerTCP(dstIP, srcIP, dstPort, srcPort, srvSeq, cSeq+uint32(len(payload)), 0x18, httpResp)
				srvSeq += uint32(len(httpResp))
				tc.onPacket(data)
			}
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := tc.connect(ctx); err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	if _, err := tc.Write([]byte("GET /generate_204 HTTP/1.1\r\n\r\n")); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	out := make([]byte, 128)
	n, err := tc.Read(out)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if !bytes.HasPrefix(out[:n], []byte("HTTP/1.1 204")) {
		t.Fatalf("unexpected response: %q", string(out[:n]))
	}
}

func buildFakeServerTCP(srcIP, dstIP net.IP, srcPort, dstPort uint16, seq, ack uint32, flags byte, payload []byte) []byte {
	pkt := make([]byte, 40+len(payload))
	pkt[0] = 0x45
	binary.BigEndian.PutUint16(pkt[2:4], uint16(len(pkt)))
	binary.BigEndian.PutUint16(pkt[6:8], 0x4000)
	pkt[8] = 64
	pkt[9] = 6
	copy(pkt[12:16], srcIP.To4())
	copy(pkt[16:20], dstIP.To4())
	binary.BigEndian.PutUint16(pkt[10:12], ipChecksum(pkt[:20]))
	binary.BigEndian.PutUint16(pkt[20:22], srcPort)
	binary.BigEndian.PutUint16(pkt[22:24], dstPort)
	binary.BigEndian.PutUint32(pkt[24:28], seq)
	binary.BigEndian.PutUint32(pkt[28:32], ack)
	pkt[32] = 0x50
	pkt[33] = flags
	binary.BigEndian.PutUint16(pkt[34:36], 65535)
	copy(pkt[40:], payload)
	binary.BigEndian.PutUint16(pkt[36:38], transportChecksum(srcIP.To4(), dstIP.To4(), 6, pkt[20:]))
	return pkt
}
