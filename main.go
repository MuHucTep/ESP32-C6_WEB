// Веб-сервер на ESP32-C6: страница и API на Go (TinyGo + espradio).
package main

import (
	_ "embed"
	"machine"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/soypat/lneto/http/httphi"
	"tinygo.org/x/drivers/netdev"
	nl "tinygo.org/x/drivers/netlink"
	link "tinygo.org/x/espradio/netlink"
)

// Задаются при прошивке через -ldflags.
var (
	ssid     string
	password string
)

//go:embed index.html
var page string

const port = 80

var clicks atomic.Uint32

func main() {
	time.Sleep(2 * time.Second) // чтобы монитор порта успел подключиться
	start := time.Now()

	var wg sync.WaitGroup

	led := machine.LED
	led.Configure(machine.PinConfig{Mode: machine.PinOutput})

	esp := &link.Esplink{}
	netdev.UseNetdev(esp)

	println("Подключаюсь к", ssid)
	for {
		err := esp.NetConnect(&nl.ConnectParams{Ssid: ssid, Passphrase: password})
		if err == nil {
			break
		}
		println("Wi-Fi:", err.Error(), "- пробую ещё раз")
		time.Sleep(3 * time.Second)
	}

	var mux httphi.MuxSlice

	mux.Handle("/", func(ex *httphi.Exchange) {
		ex.RespondString(httphi.StatusOK, "text/html; charset=utf-8", page)
	})
	mux.Handle("/api/status", func(ex *httphi.Exchange) {
		respondJSON(ex, start, clicks.Load())
	})
	mux.Handle("/api/click", func(ex *httphi.Exchange) {
		respondJSON(ex, start, clicks.Add(1))
	})

	var router httphi.Router
	cfg := httphi.DefaultRouterConfig(4, 2048, mux.MaxPathValues())
	check("router", router.Configure(&mux, cfg))
	defer router.Shutdown()

	addr, err := esp.Addr()
	check("addr", err)
	println("Открой в браузере: http://" + addr.String())

	wg.Add(1)
	go blinkLed(led, &wg)

	check("serve", esp.ListenAndServe(&router, port))

	wg.Wait()
}

func respondJSON(ex *httphi.Exchange, start time.Time, n uint32) {
	uptime := int(time.Since(start).Seconds())
	body := `{"uptime":` + strconv.Itoa(uptime) +
		`,"clicks":` + strconv.FormatUint(uint64(n), 10) + `}`
	ex.RespondString(httphi.StatusOK, "application/json", body)
}

func check(step string, err error) {
	if err == nil {
		return
	}
	for {
		println("Ошибка", step+":", err.Error())
		time.Sleep(3 * time.Second)
	}
}

func blinkLed(led machine.Pin, wg *sync.WaitGroup) {
	defer wg.Done()

	for {
		led.Low()
		time.Sleep(time.Millisecond * 500)
		led.High()
		time.Sleep(time.Millisecond * 500)
	}
}
