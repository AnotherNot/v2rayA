package router

import (
	"context"
	"crypto/md5"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/v2rayA/v2rayA/common"
	"github.com/v2rayA/v2rayA/conf"
	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/pkg/server/jwt"
	"github.com/v2rayA/v2rayA/pkg/server/reqCache"
	"github.com/v2rayA/v2rayA/pkg/util/log"
	"github.com/v2rayA/v2rayA/server/controller"
	"github.com/vearutop/statigz"
)

var (
	httpServerMu sync.Mutex
	httpServer   *http.Server
)

//go:embed web
var webRoot embed.FS

// relativeFS implements fs.FS
type relativeFS struct {
	root        fs.FS
	relativeDir string
}

func (c relativeFS) Open(name string) (fs.File, error) {
	return c.root.Open(filepath.Join(c.relativeDir, name))
}

func cachedHTML(html []byte) func(ctx *gin.Context) {
	etag := fmt.Sprintf("W/%x", md5.Sum(html))
	h := string(html)
	return func(ctx *gin.Context) {
		if ctx.IsAborted() {
			return
		}
		ctx.Header("Content-Type", "text/html; charset=utf-8")
		// no-cache: the entry page names hashed assets that vanish on every
		// upgrade; a copy served from cache without revalidation loads a
		// bundle that no longer exists and shows a blank page. The ETag
		// still makes the revalidation a 304.
		ctx.Header("Cache-Control", "no-cache")
		ctx.Header("ETag", etag)
		if match := ctx.GetHeader("If-None-Match"); match != "" {
			if strings.Contains(match, etag) {
				ctx.Status(http.StatusNotModified)
				return
			}
		}
		ctx.String(http.StatusOK, h)
	}
}

func safeStatigzHandler(fsys fs.FS) (http.Handler, bool) {
	fi, err := fs.Stat(fsys, ".")
	if err != nil || !fi.IsDir() {
		return nil, false
	}

	readDirFS, ok := fsys.(fs.ReadDirFS)
	if !ok {
		return nil, false
	}

	var handler http.Handler
	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		handler = statigz.FileServer(readDirFS)
	}()

	if panicked || handler == nil {
		return nil, false
	}

	return handler, true
}

func registerEmbeddedRoute(r gin.IRoutes, routePrefix string, fsCandidates ...fs.FS) bool {
	prefix := ""
	if group, ok := r.(*gin.RouterGroup); ok {
		prefix = group.BasePath()
	} else if engine, ok := r.(*gin.Engine); ok {
		prefix = engine.BasePath()
	}
	staticPrefix := filepath.ToSlash(filepath.Join(prefix, routePrefix))
	if !strings.HasPrefix(staticPrefix, "/") {
		staticPrefix = "/" + staticPrefix
	}

	for _, candidate := range fsCandidates {
		if candidate == nil {
			continue
		}

		handler, ok := safeStatigzHandler(candidate)
		if !ok {
			continue
		}

		stripped := http.StripPrefix(staticPrefix, handler)
		r.GET(routePrefix+"/*w", func(c *gin.Context) {
			stripped.ServeHTTP(c.Writer, c.Request)
		})
		return true
	}

	return false
}

func ServeGUI(r gin.IRoutes) {
	webDir := conf.GetEnvironmentConfig().WebDir
	if webDir == "" {
		webFS, err := fs.Sub(webRoot, "web")
		if err != nil {
			log.Fatal("fs.Sub: %v", err)
		}

		// --- /static/* route (used by legacy gui Vite build) ---
		var staticCandidates []fs.FS
		if sub, subErr := fs.Sub(webFS, "static"); subErr == nil {
			staticCandidates = append(staticCandidates, sub)
		}
		// Backward-compatible fallback for legacy builds that emit hashed assets at web root.
		staticCandidates = append(staticCandidates, webFS)
		_ = registerEmbeddedRoute(r, "/static", staticCandidates...)

		// --- /_nuxt/* route (used by ngui Nuxt 3 build) ---
		if sub, subErr := fs.Sub(webFS, "_nuxt"); subErr == nil {
			_ = registerEmbeddedRoute(r, "/_nuxt", sub)
		}

		f, err := webFS.Open("index.html")
		if err != nil {
			log.Fatal("webFS.Open index.html:", err)
		}
		defer f.Close()
		html, err := io.ReadAll(f)
		if err != nil {
			log.Fatal("ReadAll index.html: %v", err)
		}
		r.GET("/", cachedHTML(html))
		if favicon, favErr := webFS.Open("favicon.ico"); favErr == nil {
			defer favicon.Close()
			favData, _ := io.ReadAll(favicon)
			r.GET("/favicon.ico", func(c *gin.Context) {
				c.Data(http.StatusOK, "image/x-icon", favData)
			})
		}
	} else {
		if _, err := os.Stat(webDir); os.IsNotExist(err) {
			log.Warn("web files cannot be found at %v. web UI cannot be served", webDir)
		} else {
			// --- /static/* route (dev mode, legacy gui) ---
			staticDir := filepath.Join(webDir, "static")
			if info, statErr := os.Stat(staticDir); statErr == nil && info.IsDir() {
				r.Static("/static", staticDir)
			} else {
				// Backward-compatible fallback for legacy builds that emit hashed assets at web root.
				r.Static("/static", webDir)
			}

			// --- /_nuxt/* route (dev mode, ngui) ---
			// Directory not existing is silently skipped, compatible with legacy gui dev mode
			nuxtDir := filepath.Join(webDir, "_nuxt")
			if info, statErr := os.Stat(nuxtDir); statErr == nil && info.IsDir() {
				r.Static("/_nuxt", nuxtDir)
			}

			f, err := os.Open(filepath.Join(webDir, "index.html"))
			if err != nil {
				log.Fatal("Open index.html: %v", err)
			}
			defer f.Close()
			html, err := io.ReadAll(f)
			if err != nil {
				log.Fatal("ReadAll index.html: %v", err)
			}
			r.GET("/", cachedHTML(html))
			favPath := filepath.Join(webDir, "favicon.ico")
			if _, favErr := os.Stat(favPath); favErr == nil {
				r.StaticFile("/favicon.ico", favPath)
			}
		}
	}

	app := conf.GetEnvironmentConfig()

	if app.Socket != "" {
		log.Alert("v2rayA is listening at unix:%v", app.Socket)
		return
	}

	ip, port, _ := net.SplitHostPort(app.Address)
	addrs, err := net.InterfaceAddrs()
	if net.ParseIP(ip).IsUnspecified() && err == nil {
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok {
				printRunningAt("http://" + net.JoinHostPort(ipnet.IP.String(), port))
			}
		}
	} else {
		printRunningAt("http://" + app.Address)
	}
}

func nocache(c *gin.Context) {
	c.Header("Cache-Control", "no-cache, no-store, max-age=0, must-revalidate")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")
}

func newEngine(app *conf.Params, security securityConfig) *gin.Engine {
	engine := gin.New()
	//ginpprof.Wrap(engine)
	engine.Use(gin.Recovery())
	engine.Use(security.securityHeaders())
	// The Host and Origin checks run before CORS: a preflight from a
	// rebinding name or an unlisted origin must not be answered at all.
	// A group-owned socket relies on the kernel's 0660 mode instead of the
	// same-UID check.
	if app.SocketGroup == "" {
		engine.Use(peerCredGuard())
	}
	engine.Use(security.hostGuard(), security.csrfGuard(), jsonBodyGuard())
	corsConfig := cors.Config{
		AllowOrigins:     security.originList(),
		AllowMethods:     []string{"GET", "POST", "DELETE", "PUT", "PATCH", "OPTIONS", "HEAD"},
		AllowHeaders:     []string{"Authorization", "Content-Type", "Accept", "Origin", common.RequestIdHeader},
		ExposeHeaders:    []string{"Content-Disposition"},
		AllowWebSockets:  true,
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}
	// gin-contrib/cors refuses to build a config with no origin at all.
	// Same-origin requests need no CORS headers, so an empty allowlist
	// simply installs no CORS middleware; cross-origin callers get nothing.
	if len(corsConfig.AllowOrigins) > 0 {
		engine.Use(cors.New(corsConfig))
	}
	root := engine.Group(app.BaseUrl)
	// Authentication and the version probe run an exec or a bcrypt hash on
	// an unauthenticated request; the buckets keep one client from queueing
	// work faster than the service can finish it.
	loginLimiter := newRateLimiter(10, 5)
	accountLimiter := newRateLimiter(5, 3)
	refreshLimiter := newRateLimiter(30, 10)
	versionLimiter := newRateLimiter(120, 30)
	noAuth := root.Group("api",
		limitBody(maxAPIBodyBytes),
		nocache,
		reqCache.ReqCache,
	)
	{
		noAuth.GET("version", versionLimiter.middleware(), controller.GetVersion)
		noAuth.POST("login", loginLimiter.middleware(), controller.PostLogin)
		noAuth.POST("refresh", refreshLimiter.middleware(), controller.PostRefresh)
		noAuth.GET("account", controller.GetAccount)
		noAuth.POST("account", accountLimiter.middleware(), controller.PostAccount)
		// The message socket authenticates the handshake itself: it reads
		// the token from Sec-WebSocket-Protocol, while JWTAuth also accepts
		// the token from the query string.
		noAuth.GET("message", controller.WsMessage(security.originAllowedRequest))
	}
	auth := root.Group("api",
		limitBody(maxAPIBodyBytes),
		nocache,
		func(ctx *gin.Context) {
			if !configure.HasAnyAccounts() {
				common.Response(ctx, common.UNAUTHORIZED, gin.H{
					"first": true,
				})
				ctx.Abort()
				return
			}
		},
		jwt.JWTAuth(false),
		reqCache.ReqCache,
	)
	{
		auth.POST("import", controller.PostImport)
		auth.POST("logout", controller.PostLogout)
		auth.GET("touch", controller.GetTouch)
		auth.DELETE("touch", controller.DeleteTouch)
		auth.POST("connection", controller.PostConnection)
		auth.DELETE("connection", controller.DeleteConnection)
		auth.POST("v2ray", controller.PostV2ray)
		auth.DELETE("v2ray", controller.DeleteV2ray)
		auth.GET("nodeLatency", controller.GetNodeLatency)
		auth.GET("pingLatency", controller.GetPingLatency)
		auth.GET("httpLatency", controller.GetHttpLatency)
		auth.GET("httpSpeed", controller.GetHttpSpeed)
		auth.GET("sharingAddress", controller.GetSharingAddress)
		auth.GET("remoteGFWListVersion", controller.GetRemoteGFWListVersion)
		auth.GET("remoteBlocklistVersion", controller.GetRemoteGFWListVersion)
		auth.GET("setting", controller.GetSetting)
		auth.PUT("setting", controller.PutSetting)
		auth.PUT("gfwList", controller.PutGFWList)
		auth.DELETE("gfwList", controller.DeleteGFWList)
		// Neutral spellings of the blocklist-data routes; the GFWList
		// spellings above stay for older GUIs.
		auth.PUT("blocklist", controller.PutGFWList)
		auth.DELETE("blocklist", controller.DeleteGFWList)
		auth.PUT("subscription", controller.PutSubscription)
		auth.PATCH("subscription", controller.PatchSubscription)
		auth.GET("ports", controller.GetPorts)
		auth.PUT("ports", controller.PutPorts)
		auth.GET("customInbound", controller.GetCustomInbound)
		auth.POST("customInbound", controller.PostCustomInbound)
		auth.DELETE("customInbound", controller.DeleteCustomInbound)
		auth.GET("dnsRules", controller.GetDnsRules)
		auth.PUT("dnsRules", controller.PutDnsRules)
		auth.GET("dnsSource", controller.GetDnsSource)
		auth.PUT("dnsSource", controller.PutDnsSource)
		auth.DELETE("dnsSource", controller.DeleteDnsSource)
		auth.GET("geo/assets", controller.GetGeoAssets)
		auth.GET("geo/tags", controller.GetGeoTags)
		auth.GET("geo/tag", controller.GetGeoTag)
		auth.GET("geo/domains", controller.GetGeoDomains)
		auth.GET("routingA", controller.GetRoutingA)
		auth.GET("routingSource", controller.GetRoutingSource)
		auth.PUT("routingSource", controller.PutRoutingSource)
		auth.DELETE("routingSource", controller.DeleteRoutingSource)
		auth.GET("params", controller.GetParams)
		auth.PUT("routingA", controller.PutRoutingA)
		auth.GET("outbounds", controller.GetOutbounds)
		auth.GET("outbound", controller.GetOutbound)
		auth.POST("outbound", controller.PostOutbound)
		auth.PUT("outbound", controller.PutOutbound)
		auth.PUT("outboundConnections", controller.PutOutboundConnections)
		auth.PUT("outboundSelection", controller.PutOutboundSelection)
		auth.DELETE("outbound", controller.DeleteOutbound)
		auth.GET("logger", controller.GetLogger)
		auth.GET("domainsExcluded", controller.GetDomainsExcluded)
		auth.GET("tproxyWhiteIpGroups", controller.GetTproxyWhiteIpGroups)
		auth.PUT("domainsExcluded", controller.PutDomainsExcluded)
		auth.PUT("tproxyWhiteIpGroups", controller.PutTproxyWhiteIpGroups)
	}
	return engine
}

func Run() error {
	app := conf.GetEnvironmentConfig()
	security := newSecurityConfig(app)
	if hasWildcardOrigin(app.CorsOrigins) {
		return fmt.Errorf("router: --cors-origin must list explicit origins, not *")
	}
	engine := newEngine(app, security)
	ServeGUI(engine.Group(app.BaseUrl))

	var l net.Listener
	var err error
	if app.Socket != "" {
		if err = prepareUnixSocket(app.Socket); err != nil {
			return fmt.Errorf("router: %w", err)
		}
		l, err = net.Listen("unix", app.Socket)
		if err != nil {
			return fmt.Errorf("router: failed to listen on unix socket %v: %w", app.Socket, err)
		}
		if err = secureUnixSocket(app.Socket, app.SocketGroup); err != nil {
			_ = l.Close()
			return fmt.Errorf("router: %w", err)
		}
	} else {
		addr := app.Address
		l, err = net.Listen("tcp", addr)
		if err != nil {
			return fmt.Errorf("router: failed to listen on %v: %w", addr, err)
		}
	}

	srv := newHTTPServer(engine)
	httpServerMu.Lock()
	httpServer = srv
	httpServerMu.Unlock()
	defer func() {
		httpServerMu.Lock()
		httpServer = nil
		httpServerMu.Unlock()
	}()

	err = srv.Serve(l)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

func newHTTPServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		// A request body is capped by limitBody; the read deadline stops a
		// client from holding a connection open by never finishing a body.
		ReadTimeout: 30 * time.Second,
		// Speed and latency probes run for as long as their per-node
		// timeouts allow, so the write deadline is generous but bounded:
		// an authenticated probe is not a reason to let a non-reading
		// client hold a connection forever.
		WriteTimeout: 10 * time.Minute,
		IdleTimeout:  120 * time.Second,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			cred, isUnix, err := peerCredFromConn(c)
			if !isUnix {
				return ctx
			}
			if err != nil {
				// A unix peer we cannot identify gets a UID that matches no
				// process, so peerCredGuard refuses it.
				return context.WithValue(ctx, peerCredKey{}, peerCred{uid: ^uint32(0)})
			}
			return context.WithValue(ctx, peerCredKey{}, cred)
		},
	}
}

// Shutdown gracefully stops the HTTP server started by Run.
// It is safe to call even if Run has not been called or has already returned.
func Shutdown(ctx context.Context) error {
	httpServerMu.Lock()
	srv := httpServer
	httpServerMu.Unlock()
	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}

func printRunningAt(address string) {
	log.Alert("v2rayA is listening at %v", address)
}
