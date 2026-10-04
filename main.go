// main.go
package main

import (
	"fmt"
	"net/http"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	httpcall "rideshare/pkgs/externalCall/http"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/middleware"
	"rideshare/pkgs/monitoring"
	"rideshare/services/admin"
	"rideshare/services/driver"
	general "rideshare/services/general/rest"
	general_rest "rideshare/services/general/rest"
	"rideshare/services/general/socket"
	"rideshare/services/passenger"
	"rideshare/services/pickdrop"
	"rideshare/services/ride"
	"rideshare/services/shift"
	"rideshare/services/user"
	"rideshare/worker"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	_ "github.com/jinzhu/gorm/dialects/postgres"
)

func main() {
	router := gin.Default()

	// CORS
	config := cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}

	router.Use(cors.New(config))
	router.Use(middleware.Logger(), middleware.RecoveryMiddleware(), middleware.StatsMiddleware(), middleware.HealthMiddleware())

	setup()

	router.GET("/", general_rest.GetHomePage)
	router.GET("/terms", general_rest.GetTermsAndConditions)
	router.GET("/privacy-policy", general_rest.GetPrivacyPolicy)
	router.GET("/r/:id", ride.GetOpenRideHandler)
	router.GET("/rq/:id", ride.GetOpenRideHandler)

	v1 := router.Group("/api/v1")
	{
		public := v1.Group("")
		public.Use(middleware.Public())
		{
			public.POST("/otp/resend", general.ResendOTPHandler)
			public.POST("/otp/verify", general.VerifyOTPHandler)
			public.GET("/account/delete", general_rest.GetDeletePage)
			public.POST("/approach", general.CreateApprochHandler)
			public.GET("/announcements", general_rest.GetAnnouncementsHandler)

			// TODO: this is a temp open api it will be moved to admin later
			public.POST("/sms/partner", general_rest.SaveSMSFCMHandler)

			// One account per person, whatever they do here. Registration is still
			// asked for a role at a time because each app knows which one it is, but
			// there is a single login, and a number that already has an account gets
			// the new role added to it rather than a second account of its own.
			userPublic := public.Group("/user")
			{
				userPublic.POST("/register/:role", user.RegisterHandler)
				userPublic.POST("/login", user.LoginHandler)
				userPublic.GET("/password/forgot", user.ForgotPasswordHandler)
			}

			adminPublic := public.Group("/admin")
			{
				adminPublic.POST("/login", admin.LoginAdminHandler)
			}

			driverPublic := public.Group("/driver")
			{
				driverPublic.GET("/pin/forgot", driver.ForgotPinHandler)
				driverPublic.POST("/rate", driver.RateDriverHandler)
			}

			ridePublic := public.Group("/ride")
			{
				ridePublic.GET("/filtered", ride.GetFilteredRidesHandler)
				ridePublic.GET("", ride.GetRideHandler)
				ridePublic.GET("/request", passenger.GetRideRequestHandler)
			}

			passengerPublic := public.Group("/passenger")
			{
				passengerPublic.POST("/seat/book", passenger.BookSeatHandler)
				passengerPublic.POST("/ride/request", passenger.RideRequestHandler)

				// these follow a device rather than an account, so that somebody who
				// has not signed in still hears about the places they care about
				passengerPublic.GET("/notification/settings", passenger.GetNotificationSettingsHandler)
				passengerPublic.PUT("/notification/settings", passenger.SaveNotificationSettingsHandler)
			}

			// Pick & Drop advertisements, searchable by anybody looking for a service
			pickDropPublic := public.Group("/pickdrop")
			{
				pickDropPublic.GET("/advertisements/search", pickdrop.SearchAdvertisementsHandler)
			}
		}

		protected := v1.Group("")
		{
			adminProtected := protected.Group("/admin")
			adminProtected.Use(middleware.RequireRole(constants.Role_Admin))
			{
				adminProtected.GET("/rides", admin.GetRidesHandler)
				adminProtected.GET("/vehicles", admin.GetVehiclesHandler)
				adminProtected.GET("/drivers", admin.GetDriverDetailsHandler)
				adminProtected.DELETE("/driver", admin.DeleteDriverHandler)
				adminProtected.POST("/broadcast", admin.AdminBroadcastHandler)
				adminProtected.GET("/approch", admin.GetApprochRequestsHandler)
				adminProtected.POST("/announcement", admin.AnnouncementHandler)

				// the whole platform at a glance
				adminProtected.GET("/overview", admin.GetOverviewHandler)

				// moderation: switch an account off rather than destroying it
				adminProtected.PATCH("/driver/status", admin.UpdateDriverStatusHandler)

				// passenger accounts
				adminProtected.GET("/passengers", admin.GetPassengersHandler)
				adminProtected.GET("/passenger", admin.GetPassengerProfileHandler)
				adminProtected.PATCH("/passenger/status", admin.UpdatePassengerStatusHandler)
				adminProtected.DELETE("/passenger", admin.DeletePassengerHandler)

				// Pick & Drop is still run by each service's own owner, the admin
				// console only ever looks
				adminProtected.GET("/pickdrop/services", admin.GetPickDropServicesHandler)
				adminProtected.GET("/pickdrop/service", admin.GetPickDropServiceDetailHandler)
				adminProtected.GET("/pickdrop/advertisements", admin.GetAdvertisementsHandler)
				adminProtected.GET("/shifts", admin.GetShiftsHandler)
				adminProtected.GET("/shift/requests", admin.GetShiftRequestsHandler)
			}

			// what somebody can only do while they are driving. Everything about the
			// person behind the wheel rather than about the driving itself, their
			// profile, their password, their session, lives under /user.
			driverProtected := protected.Group("/driver")
			driverProtected.Use(middleware.RequireRole(constants.Role_Driver))
			{
				driverProtected.POST("/pin", driver.SetDriverPinHandler)
				driverProtected.GET("/rides", ride.DriverRideHandler)
				driverProtected.PATCH("/ride/update", ride.UpdateRideHandler)
				// the driving side of the account: the vehicle, the rating and the pin.
				// The person themselves is read through /user/info.
				driverProtected.GET("/info", driver.DriverProfileInfoHandler)
				driverProtected.GET("/ratings", driver.GetDriverRatingsHandler)
				driverProtected.DELETE("/delete", driver.DeleteDriverProfileHandler)
				driverProtected.POST("/pin/reset", driver.ChangePinHandler)
				driverProtected.POST("/seat/book", driver.BookSeatHandler)
				driverProtected.GET("/bookings", driver.GetBookSeatHandler)
				driverProtected.GET("/ride/requests", passenger.GetRideRequestsHandler)
				driverProtected.GET("/booking/reserve", driver.ReserveSeatHandler)

				// the places a driver follows to hear about ride requests
				driverProtected.GET("/notification/settings", driver.GetNotificationSettingsHandler)
				driverProtected.PUT("/notification/settings", driver.SaveNotificationSettingsHandler)

				/*
					// NOTE: this feature is not needed atm
						driverProtected.POST("/book/ride", ride.BookSeatByDriverHandler)
						driverProtected.GET("/seats/booked", ride.GetBookSeatsHandler)
						driverProtected.DELETE("/seat/booked", ride.UpdateBookSeatHandler)
				*/
			}

			vehicleProtected := protected.Group("/vehicle")
			vehicleProtected.Use(middleware.RequireRole(constants.Role_Driver))
			{
				vehicleProtected.GET("/", driver.GetVehicleHandler)
				vehicleProtected.PATCH("/update", driver.UpdateVehicleHandler)
				vehicleProtected.POST("/register", driver.RegisterVehicleHandler)
			}

			rideProtected := protected.Group("/ride")
			rideProtected.Use(middleware.RequireRole(constants.Role_Driver))
			{
				rideProtected.POST("/create", ride.CreateRideHandler)
				rideProtected.GET("/templates", ride.GetRideTemplatesHandler)
				rideProtected.DELETE("/template", ride.DeleteRideTemplatesHandler)
				rideProtected.DELETE("/series", ride.CancelRideSeriesHandler)
			}

			// the Pick & Drop service a driver owns, or joins as a driver
			pickDropProtected := protected.Group("/pickdrop")
			pickDropProtected.Use(middleware.RequireRole(constants.Role_Driver))
			{
				pickDropProtected.POST("", pickdrop.EnableServiceHandler)
				pickDropProtected.GET("", pickdrop.GetMyServiceHandler)
				pickDropProtected.PATCH("", pickdrop.RenameServiceHandler)
				pickDropProtected.DELETE("", pickdrop.DisableServiceHandler)
				pickDropProtected.GET("/search", pickdrop.SearchServicesHandler)

				// the owner's own vehicles, and the vehicles a joining driver offers
				pickDropProtected.POST("/vehicles", pickdrop.AddServiceVehiclesHandler)
				pickDropProtected.DELETE("/vehicle", pickdrop.RemoveServiceVehicleHandler)
				pickDropProtected.POST("/vehicles/offer", pickdrop.OfferVehiclesHandler)
				pickDropProtected.DELETE("/vehicle/offer", pickdrop.WithdrawVehicleHandler)

				// joining and leaving, and the owner deciding who gets in
				pickDropProtected.POST("/request", pickdrop.RequestJoinAsDriverHandler)
				pickDropProtected.DELETE("/leave", pickdrop.LeaveServiceAsDriverHandler)
				pickDropProtected.GET("/requests", pickdrop.GetJoinRequestsHandler)
				pickDropProtected.GET("/request", pickdrop.GetJoinRequestHandler)
				pickDropProtected.PATCH("/requests", pickdrop.DecideJoinRequestsHandler)

				// what the owner builds shifts from
				pickDropProtected.GET("/drivers/available", pickdrop.GetAvailableDriversHandler)
				pickDropProtected.GET("/vehicles/available", pickdrop.GetAvailableVehiclesHandler)
				pickDropProtected.GET("/passengers/available", pickdrop.GetAvailablePassengersHandler)

				// the owner's advertisements
				pickDropProtected.POST("/advertisement", pickdrop.CreateAdvertisementHandler)
				pickDropProtected.GET("/advertisements", pickdrop.GetMyAdvertisementsHandler)
				pickDropProtected.DELETE("/advertisement", pickdrop.DeleteAdvertisementHandler)
			}

			// the recurring shifts of a service, built by its owner and driven by
			// the drivers assigned to them
			shiftProtected := protected.Group("/shift")
			shiftProtected.Use(middleware.RequireRole(constants.Role_Driver))
			{
				shiftProtected.POST("", shift.CreateShiftHandler)
				shiftProtected.PATCH("", shift.UpdateShiftHandler)
				shiftProtected.DELETE("", shift.DeleteShiftHandler)
				shiftProtected.PUT("/passengers", shift.UpdateShiftPassengersHandler)
				shiftProtected.GET("", shift.GetServiceShiftsHandler)
				shiftProtected.GET("/detail", shift.GetShiftHandler)
				shiftProtected.GET("/mine", shift.GetDriverShiftsHandler)
				shiftProtected.GET("/history", shift.GetShiftHistoryHandler)
				shiftProtected.GET("/passengers/history", shift.GetPassengerHistoryHandler)
				shiftProtected.GET("/occurrences", shift.GetOccurrencesHandler)
				shiftProtected.GET("/attendance", shift.GetAttendanceHandler)
				shiftProtected.POST("/location", shift.SendDriverLocationHandler)
				shiftProtected.GET("/requests", shift.SearchShiftRequestsHandler)
			}

			// everything a signed in passenger can reach
			passengerProtected := protected.Group("/passenger")
			passengerProtected.Use(middleware.RequireRole(constants.Role_Passenger))
			{
				// giving up riding, which leaves the account alone if the same person
				// also drives
				passengerProtected.DELETE("/delete", passenger.DeletePassengerProfileHandler)
				// a passenger joins one Pick & Drop service and tells it when they travel
				passengerProtected.GET("/pickdrop/search", pickdrop.SearchServicesHandler)
				passengerProtected.GET("/pickdrop", pickdrop.GetPassengerMembershipHandler)
				passengerProtected.POST("/pickdrop/request", pickdrop.RequestJoinAsPassengerHandler)
				passengerProtected.DELETE("/pickdrop/leave", pickdrop.LeaveServiceAsPassengerHandler)
				passengerProtected.PUT("/availability", passenger.SetAvailabilityHandler)
				passengerProtected.GET("/availability", passenger.GetAvailabilityHandler)

				// the shifts they are on, their attendance and their travel history
				passengerProtected.GET("/shifts", shift.GetPassengerShiftsHandler)
				passengerProtected.GET("/shift/detail", shift.GetPassengerShiftHandler)
				passengerProtected.GET("/shift/attendance", shift.GetPassengerAttendanceHandler)
				passengerProtected.PATCH("/shift/attendance", shift.MarkAttendanceHandler)
				passengerProtected.GET("/shift/history", shift.GetTravelHistoryHandler)

				// rating the driver of a ride they booked, or of a shift trip they travelled
				passengerProtected.POST("/ride/rating", passenger.RateRideHandler)
				passengerProtected.POST("/shift/rating", shift.RateShiftTripHandler)

				// the requirements they put out for owners to find
				passengerProtected.POST("/shift/request", shift.CreateShiftRequestHandler)
				passengerProtected.GET("/shift/requests", shift.GetMyShiftRequestsHandler)
				passengerProtected.DELETE("/shift/request", shift.DeleteShiftRequestHandler)
			}

			// everything that is about the person rather than about one of the things
			// they do: their profile, their password, their session, their roles. No
			// role is required, only that they are signed in and their account works.
			userProtected := protected.Group("/user")
			userProtected.Use(middleware.Authenticated())
			{
				userProtected.GET("/info", user.ProfileHandler)
				userProtected.GET("/logout", user.LogoutHandler)
				userProtected.POST("/password/reset", user.ChangePasswordHandler)
				userProtected.GET("/notifications", general_rest.GetNotificationsHandler)

				// picking up another role, and switching one off without giving it up
				userProtected.GET("/roles", user.GetRolesHandler)
				userProtected.POST("/role", user.AddRoleHandler)
				userProtected.PATCH("/role/status", user.UpdateRoleStatusHandler)
			}

			protected.GET("/session", func(c *gin.Context) {
				c.Status(200)
			})
		}
	}

	worker.StartWorkers()

	go startSocketServer()

	port := configuration.ConfigurationData.RestPort
	logger.LogInfo("starting HTTPS server on port:"+port, constants.DEFAULT_SESSION)

	if strings.EqualFold(configuration.ConfigurationData.Envirnment, constants.Production) {
		logger.LogDebug("envirnment", constants.DEFAULT_SESSION, configuration.ConfigurationData.Envirnment)

		// TLS server config
		server := &http.Server{
			Addr:    ":" + port,
			Handler: router,
		}

		// Start HTTPS server
		err := server.ListenAndServeTLS(
			"/etc/letsencrypt/live/sathsawari.com/fullchain.pem",
			"/etc/letsencrypt/live/sathsawari.com/privkey.pem",
		)

		if err != nil {
			logger.LogError("server failed: "+err.Error(), constants.DEFAULT_SESSION)
		}
	} else {
		router.Run(":" + configuration.ConfigurationData.RestPort)
	}
}

func startSocketServer() {
	http.HandleFunc("/ws", socket.StatsSocketHandler)

	logger.LogInfo("Socket server on port"+configuration.ConfigurationData.SocketPort, constants.DEFAULT_SESSION)
	go http.ListenAndServe(fmt.Sprintf(":%s", configuration.ConfigurationData.SocketPort), nil)
}

func setup() {
	monitoring.NewStatsStore()
	httpcall.NewClient()
}
