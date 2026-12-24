package website

import (
	"encoding/json"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"strings"

	"rideshare/pkgs/constants"

	"github.com/gin-gonic/gin"
)

// RideFeedHandler is the list behind the site's Available Rides page
func RideFeedHandler(upstream Upstream) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")

		page := ctx.Query("page")
		if !pageNumber.MatchString(page) {
			ctx.JSON(http.StatusBadRequest, gin.H{})
			return
		}

		status, code, data, err := call(ctx, upstream.Rides, http.MethodGet, url.Values{"page": {page}}, nil)

		// the API answers an empty list as an error, which the site shows as no rides
		if err == nil && code == http.StatusNoContent {
			ctx.JSON(http.StatusOK, rideFeedResp(apiRides{}))
			return
		}

		var rides apiRides
		if err != nil || status != http.StatusOK || json.Unmarshal(data, &rides) != nil {
			ctx.JSON(http.StatusBadGateway, gin.H{"error": "unavailable"})
			return
		}

		ctx.JSON(http.StatusOK, rideFeedResp(rides))
	}
}

// ServiceFeedHandler is the list behind the site's Find a Service page
func ServiceFeedHandler(upstream Upstream) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")

		page := ctx.Query("page")
		if !pageNumber.MatchString(page) {
			ctx.JSON(http.StatusBadRequest, gin.H{})
			return
		}

		status, _, data, err := call(ctx, upstream.Services, http.MethodGet, url.Values{"page": {page}}, nil)

		var ads apiAdvertisements
		if err != nil || status != http.StatusOK || json.Unmarshal(data, &ads) != nil {
			ctx.JSON(http.StatusBadGateway, gin.H{})
			return
		}

		ctx.JSON(http.StatusOK, serviceFeedResp(ads))
	}
}

// SharedRideHandler is one ride opened from a shared link, by its id or its share code
func SharedRideHandler(upstream Upstream) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "private, no-store")
		ctx.Header("X-Robots-Tag", "noindex")

		key := ctx.Query("key")
		if !shareKey.MatchString(key) {
			ctx.JSON(http.StatusBadRequest, gin.H{})
			return
		}

		status, _, data, err := call(ctx, upstream.Ride, http.MethodGet, url.Values{constants.Ride_Key: {key}}, nil)
		if err == nil && (status == http.StatusBadRequest || status == http.StatusNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{})
			return
		}

		var shared apiSharedRide
		if err != nil || status != http.StatusOK || json.Unmarshal(data, &shared) != nil ||
			shared.Ride.StartLocation == "" || shared.Ride.EndLocation == "" {
			ctx.JSON(http.StatusBadGateway, gin.H{})
			return
		}

		ctx.JSON(http.StatusOK, sharedRideResp(shared.Ride))
	}
}

// ContactHandler takes the site's contact form
func ContactHandler(upstream Upstream) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")

		finish := func(status int) {
			ctx.JSON(status, ContactResponse{Sent: status == http.StatusOK})
		}

		if ctx.GetHeader("Sec-Fetch-Site") == "cross-site" {
			finish(http.StatusForbidden)
			return
		}
		if ctx.ContentType() != "application/json" {
			finish(http.StatusUnsupportedMediaType)
			return
		}

		body, err := io.ReadAll(io.LimitReader(ctx.Request.Body, maxContactLength+1))
		if err != nil {
			finish(http.StatusBadRequest)
			return
		}
		if len(body) > maxContactLength {
			finish(http.StatusRequestEntityTooLarge)
			return
		}

		var request ContactRequest
		if err = json.Unmarshal(body, &request); err != nil {
			finish(http.StatusBadRequest)
			return
		}

		request.Email = strings.TrimSpace(request.Email)
		request.Number = localNumber(request.Number)
		request.Type = contactType
		if _, err = mail.ParseAddress(request.Email); err != nil || request.Number == "" {
			finish(http.StatusBadRequest)
			return
		}

		forward, err := json.Marshal(request)
		if err != nil {
			finish(http.StatusInternalServerError)
			return
		}

		release, allowed, err := claimContact(ctx.ClientIP(), request.Number)
		if err != nil {
			finish(http.StatusBadGateway)
			return
		}
		if !allowed {
			finish(http.StatusTooManyRequests)
			return
		}

		status, _, _, err := call(ctx, upstream.Contact, http.MethodPost, nil, forward)
		if err != nil || status != http.StatusOK {
			release()
		}
		switch {
		case err == nil && status == http.StatusOK:
			finish(http.StatusOK)
		case err == nil && status == http.StatusBadRequest:
			finish(http.StatusBadRequest)
		default:
			finish(http.StatusBadGateway)
		}
	}
}
