package probe

import (
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

func TestReplySeq(t *testing.T) {
	v4, v6 := net.ParseIP("192.0.2.1"), net.ParseIP("2001:db8::1")
	udp := func(s string) net.Addr { return &net.UDPAddr{IP: net.ParseIP(s)} }
	echo := func(typ icmp.Type) []byte {
		b, err := (&icmp.Message{Type: typ, Body: &icmp.Echo{ID: 4242, Seq: 3}}).Marshal(nil)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	tests := []struct {
		name     string
		protocol int
		b        []byte
		peer     net.Addr
		target   net.IP
		wantOK   bool
	}{
		{"v4 reply", protocolICMPv4, echo(ipv4.ICMPTypeEchoReply), udp("192.0.2.1"), v4, true},
		{"v4 request", protocolICMPv4, echo(ipv4.ICMPTypeEcho), udp("192.0.2.1"), v4, false},
		{"v4 wrong peer", protocolICMPv4, echo(ipv4.ICMPTypeEchoReply), udp("192.0.2.2"), v4, false},
		{"v6 reply", protocolICMPv6, echo(ipv6.ICMPTypeEchoReply), udp("2001:db8::1"), v6, true},
		{"v6 request", protocolICMPv6, echo(ipv6.ICMPTypeEchoRequest), udp("2001:db8::1"), v6, false},
		{"v6 wrong peer", protocolICMPv6, echo(ipv6.ICMPTypeEchoReply), udp("2001:db8::2"), v6, false},
		{"nil peer", protocolICMPv4, echo(ipv4.ICMPTypeEchoReply), nil, v4, false},
		{"truncated", protocolICMPv4, []byte{0}, udp("192.0.2.1"), v4, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seq, ok := replySeq(tt.protocol, tt.b, tt.peer, tt.target)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && seq != 3 {
				t.Errorf("seq = %d, want 3", seq)
			}
		})
	}
}

func TestOpenError(t *testing.T) {
	tests := []struct {
		name     string
		errno    syscall.Errno
		wantHint bool
	}{
		{"EACCES", syscall.EACCES, true},
		{"EPERM", syscall.EPERM, true},
		{"EMFILE", syscall.EMFILE, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := openError("udp4", os.NewSyscallError("socket", tt.errno))
			if !errors.Is(err, tt.errno) {
				t.Errorf("error %v does not wrap %v", err, tt.errno)
			}
			if got := strings.Contains(err.Error(), "ping_group_range"); got != tt.wantHint {
				t.Errorf("hint present = %v, want %v: %v", got, tt.wantHint, err)
			}
			hint := "ping_group_range includes gid " + strconv.Itoa(os.Getegid()) + ")"
			if tt.wantHint && !strings.Contains(err.Error(), hint) {
				t.Errorf("error %q does not contain %q", err, hint)
			}
		})
	}
}
