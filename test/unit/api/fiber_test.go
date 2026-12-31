package api_test

import (
	"net"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/valyala/fasthttp"

	"github.com/hcd233/aris-mass/internal/api"
	"github.com/hcd233/aris-mass/internal/config"
)

//nolint:paralleltest // NewFiberApp 从全局配置读取可信代理列表。
func TestNewFiberAppClientIP(t *testing.T) {
	original := config.TrustedProxies
	config.TrustedProxies = []string{"10.42.0.0/16"}
	t.Cleanup(func() { config.TrustedProxies = original })

	app := api.NewFiberApp()
	app.Get("/", func(c fiber.Ctx) error { return c.SendString(c.IP()) })
	handle := app.Handler()
	for _, tc := range []struct{ peer, want string }{
		{peer: "10.42.0.2", want: "198.51.100.7"},
		{peer: "192.0.2.9", want: "192.0.2.9"},
	} {
		var ctx fasthttp.RequestCtx
		ctx.SetRemoteAddr(&net.TCPAddr{IP: net.ParseIP(tc.peer)})
		ctx.Request.SetRequestURI("/")
		ctx.Request.Header.Set(fiber.HeaderXForwardedFor, "192.0.2.1, 198.51.100.7, 10.42.0.1")
		handle(&ctx)
		if got := string(ctx.Response.Body()); got != tc.want {
			t.Errorf("peer %s: client IP = %s, want %s", tc.peer, got, tc.want)
		}
	}
}
