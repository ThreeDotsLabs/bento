package computerawake

import (
	"context"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	upower       = "org.freedesktop.UPower"
	upowerAt     = "/org/freedesktop/UPower"
	upowerDevice = "org.freedesktop.UPower.Device"
	upowerShown  = "/org/freedesktop/UPower/devices/DisplayDevice"
)

func readPower(ctx context.Context, root fs.FS) core.ComputerPower {
	ctx, cancel := context.WithTimeout(ctx, callWait)
	defer cancel()
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return kernelPower(root)
	}
	defer func() { _ = conn.Close() }()
	if p, ok := upowerPower(ctx, conn); ok {
		return p
	}
	return kernelPower(root)
}

func upowerPower(ctx context.Context, conn *dbus.Conn) (core.ComputerPower, bool) {
	all := func(at, iface string) map[string]dbus.Variant {
		var props map[string]dbus.Variant
		_ = conn.Object(upower, dbus.ObjectPath(at)).CallWithContext(ctx, "org.freedesktop.DBus.Properties.GetAll", 0, iface).Store(&props)
		return props
	}
	host, battery := all(upowerAt, upower), all(upowerShown, upowerDevice)
	if host == nil {
		return core.ComputerPower{}, false
	}
	yes := func(props map[string]dbus.Variant, name string) bool { b, _ := props[name].Value().(bool); return b }
	p := core.ComputerPower{Lid: yes(host, "LidIsPresent")}
	p.LidClosed = p.Lid && yes(host, "LidIsClosed")
	if yes(battery, "IsPresent") {
		percent, known := battery["Percentage"].Value().(float64)
		p.Battery, p.OnBattery, p.Percent, p.PercentKnown = true, yes(host, "OnBattery"), int(percent), known
	}
	return p, true
}

func kernelPower(root fs.FS) (p core.ComputerPower) {
	read := func(name string) string {
		b, _ := fs.ReadFile(root, name)
		return strings.TrimSpace(string(b))
	}
	const supplies = "sys/class/power_supply"
	entries, _ := fs.ReadDir(root, supplies)
	for _, e := range entries {
		at := path.Join(supplies, e.Name())
		if read(path.Join(at, "type")) != "Battery" || read(path.Join(at, "scope")) == "Device" {
			continue
		}
		p.Battery = true
		p.OnBattery = p.OnBattery || read(path.Join(at, "status")) == "Discharging"
		if n, err := strconv.Atoi(read(path.Join(at, "capacity"))); err == nil && (!p.PercentKnown || n > p.Percent) {
			p.Percent, p.PercentKnown = n, true
		}
	}
	const lids = "proc/acpi/button/lid"
	entries, _ = fs.ReadDir(root, lids)
	for _, e := range entries {
		p.Lid = true
		p.LidClosed = p.LidClosed || strings.HasSuffix(read(path.Join(lids, e.Name(), "state")), "closed")
	}
	return p
}
