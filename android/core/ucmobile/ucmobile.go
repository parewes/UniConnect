// Package ucmobile — UniConnect Core для Android (собирается gomobile bind в .aar).
// Тот же движок, что на ПК: sing-box + Xray + mihomo. TUN даёт системный VpnService:
// Kotlin создаёт интерфейс и отдаёт его дескриптор, а сеть по умолчанию сообщает через UpdateDefaultInterface.
package ucmobile

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	runtimeDebug "runtime/debug"
	"sync"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	sjson "github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"

	"github.com/parewes/uniconnect-core/clashout"
	"github.com/parewes/uniconnect-core/unblock"
	"github.com/parewes/uniconnect-core/xrayout"
)

// Platform — то, что даёт приложение на Kotlin.
type Platform interface {
	// OpenTun создаёт интерфейс VpnService по параметрам (JSON: mtu, address, route, dns) и возвращает его дескриптор.
	OpenTun(optionsJSON string) (int32, error)
	// Protect выводит сокет мимо VPN (VpnService.protect).
	Protect(fd int32) bool
	// Interfaces — сетевые интерфейсы телефона, JSON-массив.
	Interfaces() string
	// StartMonitor и StopMonitor включают и выключают слежение за сетью по умолчанию.
	StartMonitor()
	StopMonitor()
}

var (
	mu      sync.Mutex
	running *instance
	monMu   sync.Mutex
	monitor *defaultMonitor
)

type instance struct {
	box    *box.Box
	cancel context.CancelFunc
}

func uniContext() context.Context {
	outbounds := include.OutboundRegistry()
	xrayout.Register(outbounds)
	clashout.Register(outbounds)
	unblock.RegisterOutbound(outbounds) // «Разблокировать сервер»: исходящий type "unblock" (detour у сервера)
	return box.Context(context.Background(), include.InboundRegistry(), outbounds, include.EndpointRegistry(),
		include.DNSTransportRegistry(), include.ServiceRegistry(), include.CertificateProviderRegistry())
}

// Version — версии движков, например «sing-box 1.14.6, Xray 26.11.9, mihomo 1.19.34».
func Version() string {
	return fmt.Sprintf("sing-box %s, %s, mihomo %s (%s)", C.Version, xrayVersion(), mihomoVersion(), runtime.GOARCH)
}

// Running — запущено ли ядро.
func Running() bool {
	mu.Lock()
	defer mu.Unlock()
	return running != nil
}

// Check — разобрать конфиг без запуска.
func Check(config string) error {
	ctx := uniContext()
	_, err := sjson.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	return err
}

// Start — запустить ядро с конфигом sing-box. dir — рабочая папка (наборы правил, лог).
func Start(config string, dir string, p Platform) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("ядро упало при запуске: %v", r)
		}
	}()
	mu.Lock()
	defer mu.Unlock()
	if running != nil {
		stopLocked()
	}
	if p == nil {
		return errors.New("нет платформы")
	}
	if dir != "" {
		_ = os.MkdirAll(dir, 0o755)
		if err := os.Chdir(dir); err != nil {
			return err
		}
	}
	ctx := uniContext()
	options, err := sjson.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	if err != nil {
		return fmt.Errorf("конфиг: %w", err)
	}
	runCtx, cancel := context.WithCancel(service.ExtendContext(ctx))
	wrapper := &platformWrapper{p: p}
	service.MustRegister[adapter.PlatformInterface](runCtx, wrapper)
	instanceBox, err := box.New(box.Options{Context: runCtx, Options: options})
	if err != nil {
		cancel()
		return fmt.Errorf("создание: %w", err)
	}
	if err := instanceBox.Start(); err != nil {
		_ = instanceBox.Close()
		cancel()
		return fmt.Errorf("запуск: %w", err)
	}
	running = &instance{box: instanceBox, cancel: cancel}
	runtimeDebug.FreeOSMemory()
	return nil
}

// Stop — остановить ядро.
func Stop() error {
	mu.Lock()
	defer mu.Unlock()
	stopLocked()
	return nil
}

func stopLocked() {
	if running == nil {
		return
	}
	inst := running
	running = nil
	done := make(chan struct{})
	go func() { _ = inst.box.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(C.FatalStopTimeout):
	}
	inst.cancel()
	runtimeDebug.FreeOSMemory()
}

// UpdateDefaultInterface — Kotlin сообщает сеть по умолчанию (index = -1: сети нет).
func UpdateDefaultInterface(name string, index int32, expensive bool) {
	monMu.Lock()
	m := monitor
	monMu.Unlock()
	if m == nil {
		return
	}
	// вызов приходит из потока Java: работаем в своей горутине, как libbox
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.update(name, int(index), expensive)
	}()
	<-done
}
