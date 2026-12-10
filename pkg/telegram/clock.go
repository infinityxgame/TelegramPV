package telegram

import (
	"sync/atomic"
	"time"

	"github.com/beevik/ntp"
	"github.com/gotd/td/clock"

	"telegrampv/pkg/i18n"
	"telegrampv/pkg/logbus"
)

// synchronizedClock aplica a la hora local el desfase medido por NTP.
//
// MTProto deriva los message IDs del reloj del sistema. Si la fecha u hora
// están desfasadas, el servidor de Telegram rechaza la sesión y el panel la
// interpreta como no autorizada, mostrando el acceso aunque la sesión siga
// siendo válida. Corregir el reloj por NTP evita ese falso cierre de sesión.
type synchronizedClock struct {
	offset int64
	ready  chan struct{}
}

func newSynchronizedClock() *synchronizedClock {
	sc := &synchronizedClock{ready: make(chan struct{})}
	go sc.syncNTP()
	return sc
}

func (c *synchronizedClock) syncNTP() {
	// ready se cierra tanto si NTP responde como si se agotan los servidores,
	// para no bloquear el arranque cuando la red no permite consultar NTP.
	defer close(c.ready)

	servers := []string{"pool.ntp.org", "time.google.com", "time.cloudflare.com"}
	for _, server := range servers {
		response, err := ntp.QueryWithOptions(server, ntp.QueryOptions{Timeout: 2 * time.Second})
		if err != nil || response == nil {
			continue
		}
		if err := response.Validate(); err != nil {
			continue
		}
		atomic.StoreInt64(&c.offset, response.ClockOffset.Nanoseconds())
		logbus.Info(
			logbus.CatTelegram,
			i18n.T("telegram.ntpSynced", server, response.ClockOffset.Round(time.Millisecond)),
		)
		return
	}
	logbus.Warn(logbus.CatTelegram, i18n.T("telegram.ntpFailed"))
}

func (c *synchronizedClock) Now() time.Time {
	offset := atomic.LoadInt64(&c.offset)
	now := clock.System.Now()
	if offset != 0 {
		return now.Add(time.Duration(offset))
	}
	return now
}

func (c *synchronizedClock) Timer(d time.Duration) clock.Timer {
	return clock.System.Timer(d)
}

func (c *synchronizedClock) Ticker(d time.Duration) clock.Ticker {
	return clock.System.Ticker(d)
}
