package tunnel

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	"wrtctun/pkg/proto"
)

func TestDirectUDPServerRoundTrip(t *testing.T) {
	rxServer := make(chan []byte, 4)
	srv, err := NewDirectUDPServer("127.0.0.1:0", "secret123", 1400, func(pkt []byte) {
		cp := append([]byte(nil), pkt...)
		rxServer <- cp
	})
	if err != nil {
		t.Fatalf("NewDirectUDPServer: %v", err)
	}
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.Run(ctx)

	srvAddr := srv.conn.LocalAddr().(*net.UDPAddr)
	cliConn, err := net.DialUDP("udp4", nil, srvAddr)
	if err != nil {
		t.Fatalf("DialUDP: %v", err)
	}
	defer cliConn.Close()

	cipher, err := proto.NewASTPCipher("secret123")
	if err != nil {
		t.Fatalf("NewASTPCipher: %v", err)
	}

	// 1. Auth
	reqBytes, _ := json.Marshal(proto.AuthRequest{ClientID: "test-cli"})
	authWire, err := sealRTPDirect(cipher, proto.TagUntagged, reqBytes, 1, 0x11223344)
	if err != nil {
		t.Fatalf("seal auth: %v", err)
	}
	if _, err := cliConn.Write(authWire); err != nil {
		t.Fatalf("write auth: %v", err)
	}

	_ = cliConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 2048)
	n, err := cliConn.Read(buf)
	if err != nil {
		t.Fatalf("read auth resp: %v", err)
	}
	_, plain, err := openRTPDirect(cipher, buf[:n], proto.TagUntagged, true)
	if err != nil {
		t.Fatalf("open auth resp: %v", err)
	}
	var resp proto.AuthResponse
	if err := json.Unmarshal(plain, &resp); err != nil || !resp.OK {
		t.Fatalf("bad auth resp: %+v err=%v", resp, err)
	}

	// 2. Uplink batched IPv4 packet
	upPkt := make([]byte, 40)
	upPkt[0] = 0x45
	copy(upPkt[12:16], []byte{172, 112, 224, 100})
	copy(upPkt[16:20], []byte{1, 1, 1, 1})
	batch := proto.PackBatch([][]byte{upPkt})
	upWire, err := sealRTPDirect(cipher, resp.ClientTag, batch, 2, 0x11223344)
	if err != nil {
		t.Fatalf("seal uplink: %v", err)
	}
	if _, err := cliConn.Write(upWire); err != nil {
		t.Fatalf("write uplink: %v", err)
	}

	select {
	case got := <-rxServer:
		if len(got) != len(upPkt) || got[0] != 0x45 {
			t.Fatalf("unexpected uplink pkt len=%d", len(got))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for uplink packet at server")
	}

	// 3. Downlink IPv4 packet via SendToClient
	downPkt := make([]byte, 40)
	downPkt[0] = 0x45
	copy(downPkt[12:16], []byte{1, 1, 1, 1})
	copy(downPkt[16:20], []byte{172, 112, 224, 100})
	if !srv.SendToClient(downPkt) {
		t.Fatal("SendToClient returned false")
	}

	_ = cliConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, err = cliConn.Read(buf)
	if err != nil {
		t.Fatalf("read downlink: %v", err)
	}
	_, plainDown, err := openRTPDirect(cipher, buf[:n], resp.ClientTag, false)
	if err != nil {
		t.Fatalf("open downlink: %v", err)
	}
	pkts, err := proto.UnpackBatch(plainDown)
	if err != nil || len(pkts) != 1 || len(pkts[0]) != len(downPkt) {
		t.Fatalf("unpack downlink failed: pkts=%d err=%v", len(pkts), err)
	}
}
