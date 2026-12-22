package dns

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/opencharly/plugin-dns/params"
	"github.com/opencharly/sdk"
	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/spec"
)

// ask asks the name server the check names for the IPv4 and the IPv6 addresses of the name. The question
// goes over TCP, which every name server answers (RFC 7766), through the port core opens for it.
func ask(ctx context.Context, check *sdk.VerbCheck, in params.DnsCheck) ([]string, error) {
	address, err := check.Forward(ctx, spec.Hostname(in.Server), 53)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: check.DialTimeout()}
	var all []string
	for _, kind := range []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA} {
		found, err := query(ctx, dialer, address, string(in.Name), kind)
		if err != nil {
			return nil, callerror.Errorf("unavailable", "the name server %s: %s", in.Server, err)
		}
		all = append(all, found...)
	}
	return all, nil
}

// query returns the addresses of one kind that the name server at this address has for the name.
func query(ctx context.Context, dialer net.Dialer, address, name string, kind dnsmessage.Type) (addresses []string, err error) {
	full, err := dnsmessage.NewName(name + ".")
	if err != nil {
		return nil, err
	}
	question := dnsmessage.Question{Name: full, Type: kind, Class: dnsmessage.ClassINET}
	request := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: 1, RecursionDesired: true}, // the only question of its connection
		Questions: []dnsmessage.Question{question},
	}
	packed, err := request.AppendPack(make([]byte, 2)) // RFC 1035 §4.2.2: its length goes before a message
	if err != nil {
		return nil, err
	}
	binary.BigEndian.PutUint16(packed, uint16(len(packed)-2))

	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() }) // the check has ended
	defer func() {
		stop()
		err = errors.Join(err, ctx.Err())
		_ = conn.Close()
	}()
	if _, err := conn.Write(packed); err != nil {
		return nil, err
	}
	var size [2]byte
	if _, err := io.ReadFull(conn, size[:]); err != nil {
		return nil, fmt.Errorf("no answer: %w", err)
	}
	raw := make([]byte, binary.BigEndian.Uint16(size[:]))
	if _, err := io.ReadFull(conn, raw); err != nil {
		return nil, fmt.Errorf("half an answer: %w", err)
	}
	var answer dnsmessage.Message
	if err := answer.Unpack(raw); err != nil {
		return nil, err
	}
	if !answer.Response || answer.ID != request.ID {
		return nil, errors.New("the answer belongs to no question")
	}
	switch answer.RCode {
	case dnsmessage.RCodeNameError: // there is no such name
		return nil, nil
	case dnsmessage.RCodeSuccess:
	default:
		return nil, fmt.Errorf("it answers %s", answer.RCode)
	}
	for _, r := range answer.Answers { // for an alias too, whose target has another name
		switch body := r.Body.(type) {
		case *dnsmessage.AResource:
			addresses = append(addresses, netip.AddrFrom4(body.A).String())
		case *dnsmessage.AAAAResource:
			addresses = append(addresses, netip.AddrFrom16(body.AAAA).String())
		}
	}
	return addresses, nil
}
