package probe

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// ICMP protocol numbers from IANA. Required by icmp.ParseMessage.
const (
	protocolICMPv4 = 1
	protocolICMPv6 = 58
)

// burst opens a raw ICMP socket, sends BurstSize echo requests to ip, and
// collects matching replies until all are received or the context expires.
// It returns the RTTs of successful replies in arrival order.
//
// The implementation assumes the binary holds CAP_NET_RAW (set via setcap
// or systemd capability bounding); see docs/PLAN.md for the deployment
// privilege model.
func burst(ctx context.Context, ip net.IP) ([]time.Duration, error) {
	var (
		network    string
		listenAddr string
		msgType    icmp.Type
		protocol   int
	)
	if ip4 := ip.To4(); ip4 != nil {
		network = "ip4:icmp"
		listenAddr = "0.0.0.0"
		msgType = ipv4.ICMPTypeEcho
		protocol = protocolICMPv4
	} else {
		network = "ip6:ipv6-icmp"
		listenAddr = "::"
		msgType = ipv6.ICMPTypeEchoRequest
		protocol = protocolICMPv6
	}

	conn, err := icmp.ListenPacket(network, listenAddr)
	if err != nil {
		return nil, fmt.Errorf("probe: open %s: %w", network, err)
	}
	defer conn.Close()

	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(BurstTimeout)
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, fmt.Errorf("probe: set deadline: %w", err)
	}

	id := os.Getpid() & 0xffff
	dst := &net.IPAddr{IP: ip}

	// sendTimes tracks every sequence number we successfully transmitted,
	// so we can match replies and skip dropped sends without inflating
	// the expected reply count.
	sendTimes := make(map[int]time.Time, BurstSize)
	for seq := 0; seq < BurstSize; seq++ {
		msg := icmp.Message{
			Type: msgType,
			Code: 0,
			Body: &icmp.Echo{
				ID:   id,
				Seq:  seq,
				Data: []byte("netvitals"),
			},
		}
		b, err := msg.Marshal(nil)
		if err != nil {
			return nil, fmt.Errorf("probe: marshal seq %d: %w", seq, err)
		}
		sentAt := time.Now()
		if _, err := conn.WriteTo(b, dst); err != nil {
			// Skip this sequence; subsequent sequences may still succeed.
			continue
		}
		sendTimes[seq] = sentAt
	}

	sentCount := len(sendTimes)
	rtts := make([]time.Duration, 0, BurstSize)
	buf := make([]byte, 1500)
	for len(rtts) < sentCount {
		if err := ctx.Err(); err != nil {
			break
		}
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			// Read deadline reached or other read error: stop collecting.
			break
		}
		recvAt := time.Now()

		rm, err := icmp.ParseMessage(protocol, buf[:n])
		if err != nil {
			continue
		}
		echo, ok := rm.Body.(*icmp.Echo)
		if !ok {
			continue
		}
		if echo.ID != id {
			continue
		}
		sentAt, ok := sendTimes[echo.Seq]
		if !ok {
			continue
		}
		delete(sendTimes, echo.Seq)
		rtts = append(rtts, recvAt.Sub(sentAt))
	}

	return rtts, nil
}
