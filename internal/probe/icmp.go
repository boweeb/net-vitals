package probe

import (
	"context"
	"errors"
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

// burst opens an unprivileged ICMP datagram socket, sends BurstSize echo
// requests to ip in slots from pace, and collects matching replies until all
// are received or the context ends. Replies are read between sends, so the
// wait for a slot is never counted as RTT. It returns the RTTs of successful replies in arrival
// order.
//
// The kernel assigns each socket its own echo ID and delivers only that
// socket's replies, which keeps concurrent bursts isolated. No capabilities
// are needed, but net.ipv4.ping_group_range must include a GID of the
// process (the sysctl covers IPv6 too).
func burst(ctx context.Context, pace *pacer, ip net.IP) ([]time.Duration, error) {
	var (
		network    string
		listenAddr string
		msgType    icmp.Type
		protocol   int
	)
	if ip4 := ip.To4(); ip4 != nil {
		network = "udp4"
		listenAddr = "0.0.0.0"
		msgType = ipv4.ICMPTypeEcho
		protocol = protocolICMPv4
	} else {
		network = "udp6"
		listenAddr = "::"
		msgType = ipv6.ICMPTypeEchoRequest
		protocol = protocolICMPv6
	}

	conn, err := icmp.ListenPacket(network, listenAddr)
	if err != nil {
		return nil, openError(network, err)
	}
	defer func() { _ = conn.Close() }()

	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(BurstTimeout)
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, fmt.Errorf("probe: set deadline: %w", err)
	}

	// A blocked read does not see cancellation, so expire it.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetReadDeadline(time.Unix(1, 0)) })
	defer stop()

	dst := &net.UDPAddr{IP: ip}

	// sendTimes tracks every sequence number we successfully transmitted,
	// so we can match replies and skip dropped sends without inflating
	// the expected reply count.
	sendTimes := make(map[int]time.Time, BurstSize)
	rtts := make([]time.Duration, 0, BurstSize)
	buf := make([]byte, 1500)

	// receive records replies until the read deadline, returning nil, or
	// until no more can be read. With drain set it also returns once nothing
	// is outstanding.
	receive := func(until time.Time, drain bool) error {
		if until.After(deadline) {
			until = deadline
		}
		if err := conn.SetReadDeadline(until); err != nil {
			return err
		}
		// Checked after setting the deadline, which may have overwritten
		// the one set on cancellation.
		if err := ctx.Err(); err != nil {
			return err
		}
		for !drain || len(sendTimes) > 0 {
			n, peer, err := conn.ReadFrom(buf)
			if err != nil {
				var netErr net.Error
				if errors.As(err, &netErr) && netErr.Timeout() {
					return ctx.Err()
				}
				return err
			}
			recvAt := time.Now()

			seq, ok := replySeq(protocol, buf[:n], peer, ip)
			if !ok {
				continue
			}
			sentAt, ok := sendTimes[seq]
			if !ok {
				continue
			}
			delete(sendTimes, seq)
			rtts = append(rtts, recvAt.Sub(sentAt))
		}
		return nil
	}

	for seq := 0; seq < BurstSize; seq++ {
		msg := icmp.Message{
			Type: msgType,
			Code: 0,
			Body: &icmp.Echo{
				Seq:  seq,
				Data: []byte("netvitals"),
			},
		}
		b, err := msg.Marshal(nil)
		if err != nil {
			return nil, fmt.Errorf("probe: marshal seq %d: %w", seq, err)
		}
		if err := receive(pace.reserve(), false); err != nil {
			return rtts, nil
		}
		sentAt := time.Now()
		if _, err := conn.WriteTo(b, dst); err != nil {
			// Skip this sequence; subsequent sequences may still succeed.
			continue
		}
		sendTimes[seq] = sentAt
	}

	// A failure here only ends collection; missing replies count as loss.
	_ = receive(deadline, true)

	return rtts, nil
}

// openError wraps a socket-open failure, naming the sysctl when the failure
// is a permission error.
func openError(network string, err error) error {
	if errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("probe: open %s: %w (check that sysctl net.ipv4.ping_group_range includes gid %d)", network, err, os.Getegid())
	}
	return fmt.Errorf("probe: open %s: %w", network, err)
}

// replySeq returns the sequence number of b if it is an echo reply from
// target. Anything else, including echo requests, is rejected. The echo ID
// is not checked: the kernel assigns it per socket.
func replySeq(protocol int, b []byte, peer net.Addr, target net.IP) (int, bool) {
	addr, ok := peer.(*net.UDPAddr)
	if !ok || !addr.IP.Equal(target) {
		return 0, false
	}
	rm, err := icmp.ParseMessage(protocol, b)
	if err != nil {
		return 0, false
	}
	var want icmp.Type = ipv4.ICMPTypeEchoReply
	if protocol == protocolICMPv6 {
		want = ipv6.ICMPTypeEchoReply
	}
	if rm.Type != want {
		return 0, false
	}
	echo, ok := rm.Body.(*icmp.Echo)
	if !ok {
		return 0, false
	}
	return echo.Seq, true
}
