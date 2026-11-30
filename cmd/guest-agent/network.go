package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"

	"github.com/MosetiReagan/runstead/pkg/protocol"
)

func configureNetwork(ctx context.Context, cfg *protocol.GuestNetwork) error {
	address, err := netip.ParsePrefix(cfg.Address)
	if err != nil || !address.Addr().Is4() || address.Bits() != 30 {
		return errors.New("invalid guest IPv4 configuration")
	}
	gateway, err := netip.ParseAddr(cfg.Gateway)
	if err != nil || !address.Contains(gateway) || gateway == address.Addr() ||
		gateway != address.Masked().Addr().Next() || address.Addr() != gateway.Next() {
		return errors.New("invalid guest IPv4 gateway")
	}
	mac, err := net.ParseMAC(cfg.MAC)
	if err != nil || len(mac) != 6 || mac[0]&3 != 2 {
		return errors.New("invalid guest MAC address")
	}
	if cfg.DNS != "" {
		if dns, err := netip.ParseAddr(cfg.DNS); err != nil || !dns.Is4() || !dns.IsGlobalUnicast() || dns.IsPrivate() {
			return errors.New("invalid public guest DNS")
		}
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return err
	}
	for _, link := range interfaces {
		if !bytes.Equal(link.HardwareAddr, mac) || link.Flags&net.FlagLoopback != 0 {
			continue
		}
		for _, args := range [][]string{
			{"-4", "address", "replace", address.String(), "dev", link.Name},
			{"link", "set", "dev", link.Name, "up"},
			{"-4", "route", "replace", "default", "via", gateway.String(), "dev", link.Name},
		} {
			if output, err := exec.CommandContext(ctx, "ip", args...).CombinedOutput(); err != nil {
				return fmt.Errorf("configure guest interface: %w: %s", err, output)
			}
		}
		return writeResolver(cfg.DNS)
	}
	return errors.New("guest interface with assigned MAC is missing")
}

func writeResolver(dns string) error {
	f, err := os.CreateTemp("/etc", ".agent-runtime-resolver-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := f.Chmod(0644); err != nil {
		return err
	}
	config := "# Configured by the agent runtime\n"
	if dns != "" {
		config += "nameserver " + dns + "\n"
	}
	if _, err := f.WriteString(config); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), "/etc/resolv.conf")
}
