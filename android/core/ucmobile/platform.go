package ucmobile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"syscall"
	"unsafe"

	mc "github.com/metacubex/mihomo/constant"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/common/x/list"
	xcore "github.com/xtls/xray-core/core"
	"golang.org/x/sys/unix"
)

func xrayVersion() string   { return "Xray " + xcore.Version() }
func mihomoVersion() string { return mc.Version }

var errUnsupported = errors.New("не поддерживается на Android")

type platformWrapper struct {
	p              Platform
	networkManager adapter.NetworkManager
	myTunAddress   []netip.Addr
	mu             sync.Mutex
	defaultIface   *control.Interface
}

var _ adapter.PlatformInterface = (*platformWrapper)(nil)

func (w *platformWrapper) Initialize(nm adapter.NetworkManager) error {
	w.networkManager = nm
	return nil
}

func (w *platformWrapper) UsePlatformAutoDetectInterfaceControl() bool { return true }

func (w *platformWrapper) AutoDetectInterfaceControl(fd int) error {
	if !w.p.Protect(int32(fd)) {
		return errors.New("VpnService.protect не сработал")
	}
	return nil
}

func (w *platformWrapper) UsePlatformInterface() bool { return true }

type tunJSON struct {
	MTU     uint32   `json:"mtu"`
	Address []string `json:"address"`
	Route   []string `json:"route"`
	DNS     []string `json:"dns"`
}

func (w *platformWrapper) OpenInterface(options *tun.Options, _ option.TunPlatformOptions) (tun.Tun, error) {
	routes, err := options.BuildAutoRouteRanges(true)
	if err != nil {
		return nil, err
	}
	req := tunJSON{MTU: options.MTU}
	for _, a := range options.Inet4Address {
		req.Address = append(req.Address, a.String())
	}
	for _, a := range options.Inet6Address {
		req.Address = append(req.Address, a.String())
	}
	for _, r := range routes {
		req.Route = append(req.Route, r.String())
	}
	if dns, err := options.Inet4DNSAddress(); err == nil {
		for _, d := range dns {
			req.DNS = append(req.DNS, d.String())
		}
	}
	b, _ := json.Marshal(req)
	fd, err := w.p.OpenTun(string(b))
	if err != nil {
		return nil, err
	}
	if fd <= 0 {
		return nil, errors.New("VpnService не дал интерфейс (нет разрешения на VPN?)")
	}
	name, err := tunName(fd)
	if err != nil {
		return nil, err
	}
	options.Name = name
	if options.InterfaceMonitor != nil {
		options.InterfaceMonitor.RegisterMyInterface(name)
	}
	dupFd, err := syscall.Dup(int(fd))
	if err != nil {
		return nil, fmt.Errorf("dup: %w", err)
	}
	options.FileDescriptor = dupFd
	addrs := make([]netip.Addr, 0, 2)
	for _, a := range options.Inet4Address {
		addrs = append(addrs, a.Addr())
	}
	for _, a := range options.Inet6Address {
		addrs = append(addrs, a.Addr())
	}
	w.myTunAddress = addrs
	return tun.New(*options)
}

func tunName(fd int32) (string, error) {
	var ifr [unix.IFNAMSIZ + 64]byte
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(unix.TUNGETIFF), uintptr(unsafe.Pointer(&ifr[0])))
	if errno != 0 {
		return "", fmt.Errorf("имя TUN: %w", errno)
	}
	return unix.ByteSliceToString(ifr[:]), nil
}

func (w *platformWrapper) ProcessPlatformOptions(option.TunPlatformOptions) error { return nil }

func (w *platformWrapper) UsePlatformDefaultInterfaceMonitor() bool { return true }

func (w *platformWrapper) CreateDefaultInterfaceMonitor(l logger.Logger) tun.DefaultInterfaceMonitor {
	m := &defaultMonitor{w: w, logger: l}
	monMu.Lock()
	monitor = m
	monMu.Unlock()
	return m
}

func (w *platformWrapper) UsePlatformNetworkInterfaces() bool { return true }

type ifaceJSON struct {
	Name      string   `json:"name"`
	Index     int      `json:"index"`
	MTU       int      `json:"mtu"`
	Addresses []string `json:"addresses"`
	Type      string   `json:"type"`
	DNS       []string `json:"dns"`
	Metered   bool     `json:"metered"`
}

func (w *platformWrapper) NetworkInterfaces() ([]adapter.NetworkInterface, error) {
	var list []ifaceJSON
	if err := json.Unmarshal([]byte(w.p.Interfaces()), &list); err != nil {
		return nil, fmt.Errorf("интерфейсы: %w", err)
	}
	seen := map[string]bool{}
	out := make([]adapter.NetworkInterface, 0, len(list))
	for _, it := range list {
		if it.Name == "" || seen[it.Name] {
			continue
		}
		seen[it.Name] = true
		var prefixes []netip.Prefix
		for _, a := range it.Addresses {
			if p, err := netip.ParsePrefix(a); err == nil {
				prefixes = append(prefixes, p)
			}
		}
		t := C.InterfaceTypeOther
		switch it.Type {
		case "wifi":
			t = C.InterfaceTypeWIFI
		case "cellular":
			t = C.InterfaceTypeCellular
		case "ethernet":
			t = C.InterfaceTypeEthernet
		}
		out = append(out, adapter.NetworkInterface{
			Interface: control.Interface{
				Index: it.Index, MTU: it.MTU, Name: it.Name, Addresses: prefixes,
				Flags: net.FlagUp | net.FlagRunning | net.FlagMulticast,
			},
			Type:       t,
			DNSServers: it.DNS,
			Expensive:  it.Metered,
		})
	}
	return out, nil
}

func (w *platformWrapper) UnderNetworkExtension() bool              { return false }
func (w *platformWrapper) NetworkExtensionIncludeAllNetworks() bool { return false }
func (w *platformWrapper) ClearDNSCache()                           {}
func (w *platformWrapper) RequestPermissionForWIFIState() error     { return nil }
func (w *platformWrapper) ReadWIFIState(context.Context) adapter.WIFIState {
	return adapter.WIFIState{}
}
func (w *platformWrapper) UsePlatformConnectionOwnerFinder() bool { return false }
func (w *platformWrapper) FindConnectionOwner(*adapter.FindConnectionOwnerRequest) (*adapter.ConnectionOwner, error) {
	return nil, errUnsupported
}
func (w *platformWrapper) UsePlatformWIFIMonitor() bool                 { return false }
func (w *platformWrapper) UsePlatformNotification() bool                { return false }
func (w *platformWrapper) SendNotification(*adapter.Notification) error { return nil }
func (w *platformWrapper) CancelNotification(string, int32) error       { return nil }
func (w *platformWrapper) MyInterfaceAddress() []netip.Addr             { return w.myTunAddress }
func (w *platformWrapper) UsePlatformNeighborResolver() bool            { return false }
func (w *platformWrapper) StartNeighborMonitor(adapter.NeighborUpdateListener) error {
	return errUnsupported
}
func (w *platformWrapper) CloseNeighborMonitor(adapter.NeighborUpdateListener) error { return nil }
func (w *platformWrapper) UsePlatformShell() bool                                    { return false }
func (w *platformWrapper) CheckPlatformShell() error                                 { return errUnsupported }
func (w *platformWrapper) OpenShellSession(*adapter.PlatformUser, string, []string, string, int32, int32) (adapter.ShellSession, error) {
	return nil, errUnsupported
}
func (w *platformWrapper) LookupUser(string) (*adapter.PlatformUser, error) {
	return nil, errUnsupported
}
func (w *platformWrapper) LookupSFTPServer() (string, error)     { return "", errUnsupported }
func (w *platformWrapper) ReadSystemSSHHostKey() ([]byte, error) { return nil, errUnsupported }
func (w *platformWrapper) TailscaleHostname() string             { return "uniconnect-android" }
func (w *platformWrapper) UsePlatformBridge() bool               { return false }
func (w *platformWrapper) CreateBridge(adapter.BridgeOptions) (adapter.BridgeSession, error) {
	return nil, errUnsupported
}

// --- сеть по умолчанию (Wi-Fi / мобильная) от ConnectivityManager ---

type defaultMonitor struct {
	w           *platformWrapper
	logger      logger.Logger
	callbacks   list.List[tun.DefaultInterfaceUpdateCallback]
	myIfaces    []string
	initialized bool
}

var _ tun.DefaultInterfaceMonitor = (*defaultMonitor)(nil)

func (m *defaultMonitor) Start() error { m.w.p.StartMonitor(); return nil }

func (m *defaultMonitor) Close() error {
	m.w.p.StopMonitor()
	monMu.Lock()
	if monitor == m {
		monitor = nil
	}
	monMu.Unlock()
	return nil
}

func (m *defaultMonitor) DefaultInterface() *control.Interface {
	m.w.mu.Lock()
	defer m.w.mu.Unlock()
	return m.w.defaultIface
}

func (m *defaultMonitor) OverrideAndroidVPN() bool { return false }
func (m *defaultMonitor) AndroidVPNEnabled() bool  { return false }

func (m *defaultMonitor) RegisterCallback(cb tun.DefaultInterfaceUpdateCallback) *list.Element[tun.DefaultInterfaceUpdateCallback] {
	m.w.mu.Lock()
	defer m.w.mu.Unlock()
	return m.callbacks.PushBack(cb)
}

func (m *defaultMonitor) UnregisterCallback(e *list.Element[tun.DefaultInterfaceUpdateCallback]) {
	m.w.mu.Lock()
	defer m.w.mu.Unlock()
	m.callbacks.Remove(e)
}

func (m *defaultMonitor) RegisterMyInterface(name string) {
	m.w.mu.Lock()
	defer m.w.mu.Unlock()
	m.myIfaces = append(m.myIfaces, name)
}

func (m *defaultMonitor) MyInterfaces() []string {
	m.w.mu.Lock()
	defer m.w.mu.Unlock()
	return m.myIfaces
}

func (m *defaultMonitor) update(name string, index int, _ bool) {
	if nm := m.w.networkManager; nm != nil {
		if err := nm.UpdateInterfaces(); err != nil && m.logger != nil {
			m.logger.Error("обновление интерфейсов: ", err)
		}
	}
	m.w.mu.Lock()
	if index < 0 {
		m.w.defaultIface = nil
		m.initialized = true
		cbs := m.callbacks.Array()
		m.w.mu.Unlock()
		for _, cb := range cbs {
			cb(nil, 0)
		}
		return
	}
	var next *control.Interface
	if nm := m.w.networkManager; nm != nil {
		if it, err := nm.InterfaceFinder().ByIndex(index); err == nil {
			next = it
		}
	}
	if next == nil {
		next = &control.Interface{Index: index, Name: name}
	}
	old := m.w.defaultIface
	m.w.defaultIface = next
	if m.initialized && old != nil && old.Name == next.Name && old.Index == next.Index {
		m.w.mu.Unlock()
		return
	}
	m.initialized = true
	cbs := m.callbacks.Array()
	m.w.mu.Unlock()
	for _, cb := range cbs {
		cb(next, 0)
	}
}
