package website

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"

	"rideshare/pkgs/configuration"

	"github.com/gin-gonic/gin"
)

var sharedPath = regexp.MustCompile(`^[\w.~-]{0,256}$`)

func dir() string {
	if path := configuration.ConfigurationData.General.WebsitePath; path != "" {
		return path
	}
	return DefaultPath
}

// RegisterPages serves the built site. It returns false, and registers nothing, when
// the site has not been built, so that the caller can keep serving what it did before.
func RegisterPages(router gin.IRouter) bool {
	root := dir()
	if _, err := os.Stat(filepath.Join(root, "index.html")); err != nil {
		return false
	}

	file := func(route, name, cache string) {
		handler := func(ctx *gin.Context) {
			ctx.Header("Cache-Control", cache)
			ctx.File(filepath.Join(root, name))
		}
		router.GET(route, handler)
		router.HEAD(route, handler)
	}

	// http.ServeFile redirects any request for a path ending in index.html, so the
	// pages are read and written here
	page := func(route, name string) {
		handler := func(ctx *gin.Context) {
			data, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				ctx.Status(http.StatusNotFound)
				return
			}
			ctx.Header("Cache-Control", pageCache)
			ctx.Data(http.StatusOK, "text/html; charset=utf-8", data)
		}
		router.GET(route, handler)
		router.HEAD(route, handler)
	}

	page("/", "index.html")
	page("/rides/", "rides/index.html")
	page("/services/", "services/index.html")

	file("/robots.txt", "robots.txt", pageCache)
	file("/sitemap.xml", "sitemap.xml", pageCache)
	file("/sathsawari.png", "sathsawari.png", pageCache)

	// the names carry a hash of their content, so a copy never goes stale
	assets := router.Group("/assets")
	assets.Use(func(ctx *gin.Context) { ctx.Header("Cache-Control", assetCache) })
	assets.StaticFS("/", gin.Dir(filepath.Join(root, "assets"), false))

	return true
}

// RegisterEndpoints adds what the pages call, and the older forms of the shared ride
// link. /r/:id is not among them: the API already redirects it.
func RegisterEndpoints(router gin.IRoutes, upstream Upstream) {
	router.GET("/available-rides", RideFeedHandler(upstream))
	router.GET("/available-services", ServiceFeedHandler(upstream))
	router.GET("/shared-ride", SharedRideHandler(upstream))
	router.POST("/contact-message", ContactHandler(upstream))

	router.GET("/r", redirectToReserve)
	router.GET("/share", redirectToReserve)
	router.GET("/share/:id", redirectToReserve)
	router.GET("/reserve", redirectToReserve)
	router.GET("/reserve/:id", redirectToReserve)
}

func redirectToReserve(ctx *gin.Context) {
	query := ctx.Request.URL.Query()
	query.Set("page", "reserve")

	if key := ctx.Param("id"); key != "" && sharedPath.MatchString(key) {
		query.Set("key", key)
	}

	ctx.Header("Cache-Control", "no-store")
	ctx.Redirect(http.StatusFound, (&url.URL{Path: "/", RawQuery: query.Encode()}).String())
}
