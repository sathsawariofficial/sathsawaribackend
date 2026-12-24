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
	"rideshare/pkgs/utils"
	"rideshare/services/admin"
	"rideshare/services/agent"
	"rideshare/services/chat"
	"rideshare/services/driver"
	general "rideshare/services/general/rest"
	general_rest "rideshare/services/general/rest"
	"rideshare/services/general/socket"
	"rideshare/services/passenger"
	"rideshare/services/pickdrop"
	"rideshare/services/ride"
	"rideshare/services/shift"
	"rideshare/services/user"
	"rideshare/services/website"
	"rideshare/worker"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	_ "github.com/jinzhu/gorm/dialects/postgres"
)

func main() {
	// the database package has already migrated by the time main runs, and a failed
	// migration panics there, so reaching this line is success
	if configuration.MigrateOnly {
		logger.LogInfo("database migrated, exiting because of -migrate-only", constants.DEFAULT_SESSION)
		fmt.Println("migration complete")
		return
	}

	// debug mode prints every route and its handler at startup, never wanted in production
	if strings.EqualFold(configuration.ConfigurationData.Envirnment, constants.Production) {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.Default()

	// CORS
	config := cors.Config{
		AllowOrigins:  []string{"*"},
		AllowMethods:  []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:  []string{"Origin", "Content-Type", "Authorization", constants.Sub_Account_Header},
		ExposeHeaders: []string{"Content-Length"},
		// sessions travel in the Authorization header, never in cookies, so no origin is
		// ever trusted with credentials
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}

	router.Use(cors.New(config))

	// the website's pages and files go in ahead of the request logger, which would
	// otherwise write every one of them into the log
	hasWebsite := website.RegisterPages(router)

	router.Use(middleware.Logger(), middleware.RecoveryMiddleware(), middleware.StatsMiddleware(), middleware.HealthMiddleware())

	setup()

	// without a built website the single page in docs is served as it was before
	if !hasWebsite {
		router.GET("/", general_rest.GetHomePage)
	}
	website.RegisterEndpoints(router, website.Upstream{
		Rides:    ride.GetFilteredRidesHandler,
		Services: pickdrop.SearchAdvertisementsHandler,
		Ride:     ride.GetRideHandler,
		Contact:  general.CreateApprochHandler,
	})
	router.GET("/terms", general_rest.GetTermsAndConditions)
	router.GET("/privacy-policy", general_rest.GetPrivacyPolicy)
	// uploaded pictures. The names are random and the files never change, so they are
	// cached for good and a listing of the folder is never offered.
	media := router.Group("/media")
	media.Use(func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "public, max-age=31536000, immutable")
		ctx.Header("X-Content-Type-Options", "nosniff")
	})
	media.StaticFS("/", gin.Dir(utils.MediaDir(), false))

	router.GET("/r/:id", ride.GetOpenRideHandler)
	router.GET("/rq/:id", ride.GetOpenRideHandler)
	router.GET("/s/:id", shift.GetOpenShiftHandler)
	router.GET("/sr/:id", shift.GetOpenShiftHandler)
	router.GET("/p/:id", pickdrop.GetOpenServiceHandler)
	router.GET("/ad/:id", pickdrop.GetOpenAdvertisementHandler)
	router.GET("/a/:code", agent.OpenReferralHandler)

	v1 := router.Group(constants.Api_Prefix)
	{
		public := v1.Group("")
		public.Use(middleware.Public())
		{
			public.POST("/otp/resend", general.ResendOTPHandler)
			public.POST("/otp/verify", general.VerifyOTPHandler)
			public.GET("/account/delete", general_rest.GetDeletePage)
			public.POST("/approach", general.CreateApprochHandler)
			public.GET("/announcements", general_rest.GetAnnouncementsHandler)
			public.GET("/app/config", general_rest.GetAppConfigHandler)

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
				ridePublic.GET("/request", passenger.GetRideRequestHandler)
			}

			passengerPublic := public.Group("/passenger")
			{
				passengerPublic.POST("/seat/book", passenger.BookSeatHandler)
				passengerPublic.DELETE("/seat/book", passenger.CancelSeatHandler)
				passengerPublic.POST("/ride/request", passenger.RideRequestHandler)

				// these follow a device rather than an account, so that somebody who
				// has not signed in still hears about the places they care about
				passengerPublic.GET("/notification/settings", passenger.GetNotificationSettingsHandler)
				passengerPublic.PUT("/notification/settings", passenger.SaveNotificationSettingsHandler)
			}

			// whether a referral code is real, for the sign up screen
			public.GET("/referral", agent.CheckReferralHandler)

			// Pick & Drop advertisements, searchable by anybody looking for a service
			pickDropPublic := public.Group("/pickdrop")
			{
				pickDropPublic.GET("/advertisements/search", pickdrop.SearchAdvertisementsHandler)
			}
		}

		// Rides anybody may look at. A ride's booking code is only ever shown to its own
		// driver, so these also take a signed in session to know who is looking.
		rideOpen := v1.Group("/ride")
		rideOpen.Use(middleware.PublicOrSignedIn())
		{
			rideOpen.GET("/filtered", ride.GetFilteredRidesHandler)
			rideOpen.GET("", ride.GetRideHandler)
		}

		// a document the console asked for is opened with the signed link it was given,
		// which is all the proof of who is looking this needs
		v1.GET("/document", admin.ServeDocumentHandler)

		protected := v1.Group("")
		{
			adminProtected := protected.Group("/admin")
			adminProtected.Use(middleware.RequireRole(constants.Role_Admin))
			adminProtected.Use(admin.ListParams())
			{
				perm := middleware.RequirePermission

				// who the signed in admin is and what they may do, their own password,
				// and signing out for good
				adminProtected.GET("/me", admin.GetAdminMeHandler)
				adminProtected.POST("/password", admin.ChangeOwnPasswordHandler)
				adminProtected.POST("/logout", admin.LogoutAdminHandler)
				adminProtected.GET("/roles", admin.GetAdminRolesHandler)

				// each route below names the permission it needs, and the admin's role
				// either has it or does not

				// rides: every one on the platform, one in full, and taking one off
				adminProtected.GET("/rides", perm(constants.Perm_Rides_View), admin.GetRidesHandler)
				adminProtected.GET("/ride", perm(constants.Perm_Rides_View), admin.GetRideHandler)
				adminProtected.PATCH("/ride/cancel", perm(constants.Perm_Users_Manage), admin.CancelRideHandler)
				adminProtected.GET("/ride/requests", perm(constants.Perm_Rides_View), admin.GetRideRequestsHandler)
				adminProtected.GET("/bookings", perm(constants.Perm_Rides_View), admin.GetBookingsHandler)

				// vehicles
				adminProtected.GET("/vehicles", perm(constants.Perm_Vehicles_View), admin.GetVehiclesHandler)
				adminProtected.PATCH("/vehicle/status", perm(constants.Perm_Users_Manage), admin.UpdateVehicleStatusHandler)

				// drivers
				adminProtected.GET("/drivers", perm(constants.Perm_Users_View), admin.GetDriverDetailsHandler)
				adminProtected.GET("/driver", perm(constants.Perm_Users_View), admin.GetDriverHandler)
				adminProtected.PATCH("/driver", perm(constants.Perm_Users_Manage), admin.UpdateDriverHandler)
				adminProtected.DELETE("/driver", perm(constants.Perm_Users_Manage), admin.DeleteDriverHandler)
				adminProtected.GET("/user", perm(constants.Perm_Users_View), admin.GetUserViewHandler)

				// what passengers said about drivers, and taking a review down
				adminProtected.GET("/reviews", perm(constants.Perm_Users_View), admin.GetReviewsHandler)
				adminProtected.PATCH("/review", perm(constants.Perm_Users_Manage), admin.HideReviewHandler)

				// agents: who they are, who they brought, what they earn and are paid,
				// and the conversation each has with support
				adminProtected.POST("/agent", perm(constants.Perm_Agents_Manage), admin.CreateAgentHandler)
				adminProtected.GET("/agents", perm(constants.Perm_Agents_View), admin.GetAgentsHandler)
				adminProtected.GET("/agent", perm(constants.Perm_Agents_View), admin.GetAgentHandler)
				adminProtected.PATCH("/agent", perm(constants.Perm_Agents_Manage), admin.UpdateAgentHandler)
				adminProtected.PATCH("/agent/status", perm(constants.Perm_Agents_Manage), admin.UpdateAgentStatusHandler)
				adminProtected.GET("/agent/id-card", perm(constants.Perm_Agents_Manage), admin.GetAgentIDCardHandler)
				adminProtected.PUT("/agent/id-card", perm(constants.Perm_Agents_Manage), admin.ReplaceAgentIDCardHandler)
				adminProtected.GET("/agent/rates", perm(constants.Perm_Agents_View), admin.GetAgentRatesHandler)
				adminProtected.PUT("/agent/rates", perm(constants.Perm_Agents_Pay), admin.SetAgentRateHandler)
				adminProtected.DELETE("/agent/rates", perm(constants.Perm_Agents_Pay), admin.DeleteAgentRateHandler)
				adminProtected.GET("/agent/referrals", perm(constants.Perm_Agents_View), admin.GetAgentReferralsHandler)
				adminProtected.GET("/agent/earnings", perm(constants.Perm_Agents_View), admin.GetAgentEarningsHandler)
				adminProtected.POST("/agent/bonus", perm(constants.Perm_Agents_Pay), admin.AddAgentBonusHandler)
				adminProtected.GET("/agent/payments", perm(constants.Perm_Agents_View), admin.GetAgentPaymentsHandler)
				adminProtected.POST("/agent/payment", perm(constants.Perm_Agents_Pay), admin.RecordAgentPaymentHandler)
				adminProtected.DELETE("/agent/payment", perm(constants.Perm_Agents_Pay), admin.VoidAgentPaymentHandler)
				adminProtected.GET("/agent/support", perm(constants.Perm_Agents_Support), admin.GetAgentSupportThreadsHandler)
				adminProtected.GET("/agent/support/thread", perm(constants.Perm_Agents_Support), admin.GetAgentSupportThreadHandler)
				adminProtected.POST("/agent/support/reply", perm(constants.Perm_Agents_Support), admin.ReplyToAgentHandler)
				adminProtected.PATCH("/agent/support/read", perm(constants.Perm_Agents_Support), admin.MarkAgentSupportHandler)

				adminProtected.POST("/broadcast", perm(constants.Perm_Broadcast_Send), admin.AdminBroadcastHandler)
				adminProtected.POST("/announcement", perm(constants.Perm_Broadcast_Send), admin.AnnouncementHandler)

				// the get-in-touch messages, spelled both ways while the old spelling lives on
				for _, path := range []string{"/approach", "/approch"} {
					adminProtected.GET(path, perm(constants.Perm_Complaints_View), admin.GetApprochRequestsHandler)
					adminProtected.PATCH(path, perm(constants.Perm_Complaints_Manage), admin.HandleApprochHandler)
					adminProtected.POST(path+"/convert", perm(constants.Perm_Complaints_Manage), admin.ConvertApprochHandler)
				}

				// what was sent before, and taking a message back or changing it
				adminProtected.GET("/broadcasts", perm(constants.Perm_Broadcast_View), admin.GetBroadcastHistoryHandler)
				adminProtected.PATCH("/announcement", perm(constants.Perm_Broadcast_Send), admin.UpdateAnnouncementHandler)
				adminProtected.DELETE("/announcement", perm(constants.Perm_Broadcast_Send), admin.DeleteAnnouncementHandler)
				adminProtected.DELETE("/broadcast", perm(constants.Perm_Broadcast_Send), admin.DeleteBroadcastHandler)

				// the whole platform at a glance, and over a stretch of days
				adminProtected.GET("/overview", perm(constants.Perm_Overview_View), admin.GetOverviewHandler)
				adminProtected.GET("/reports", perm(constants.Perm_Reports_View), admin.GetReportsHandler)

				// money, read only: what passengers paid services and services paid drivers
				adminProtected.GET("/fees", perm(constants.Perm_Finance_View), admin.GetFeesHandler)
				adminProtected.GET("/driver/payments", perm(constants.Perm_Finance_View), admin.GetDriverPaymentsHandler)

				// moderation: switch an account off rather than destroying it
				adminProtected.PATCH("/driver/status", perm(constants.Perm_Users_Manage), admin.UpdateDriverStatusHandler)

				// the verified badge: requests waiting, and approving, rejecting or
				// revoking one
				adminProtected.GET("/verifications", perm(constants.Perm_Verifications), admin.GetVerificationsHandler)
				adminProtected.PATCH("/verification", perm(constants.Perm_Verifications), admin.DecideVerificationHandler)
				adminProtected.GET("/verification/document", perm(constants.Perm_Verifications), admin.GetVerificationDocumentHandler)

				// passenger accounts
				adminProtected.GET("/passengers", perm(constants.Perm_Users_View), admin.GetPassengersHandler)
				adminProtected.GET("/passenger", perm(constants.Perm_Users_View), admin.GetPassengerProfileHandler)
				adminProtected.PATCH("/passenger/status", perm(constants.Perm_Users_Manage), admin.UpdatePassengerStatusHandler)
				adminProtected.DELETE("/passenger", perm(constants.Perm_Users_Manage), admin.DeletePassengerHandler)

				// Pick & Drop is still run by each service's own owner, the admin
				// console only ever looks
				adminProtected.GET("/pickdrop/services", perm(constants.Perm_Pickdrop_View), admin.GetPickDropServicesHandler)
				adminProtected.GET("/pickdrop/service", perm(constants.Perm_Pickdrop_View), admin.GetPickDropServiceDetailHandler)
				adminProtected.GET("/pickdrop/advertisements", perm(constants.Perm_Pickdrop_View), admin.GetAdvertisementsHandler)
				adminProtected.GET("/shifts", perm(constants.Perm_Shifts_View), admin.GetShiftsHandler)
				adminProtected.GET("/shift", perm(constants.Perm_Shifts_View), admin.GetShiftHandler)
				adminProtected.GET("/shift/requests", perm(constants.Perm_Shifts_View), admin.GetShiftRequestsHandler)

				// admin accounts and the roles they hold
				adminProtected.GET("/admins", perm(constants.Perm_Admins_Manage), admin.GetAdminsHandler)
				adminProtected.POST("/admin", perm(constants.Perm_Admins_Manage), admin.CreateAdminHandler)
				adminProtected.PATCH("/admin", perm(constants.Perm_Admins_Manage), admin.UpdateAdminHandler)
				adminProtected.DELETE("/admin", perm(constants.Perm_Admins_Manage), admin.DeleteAdminHandler)
				adminProtected.POST("/password/reset", perm(constants.Perm_Admins_Manage), admin.ResetAdminPasswordHandler)

				// who did what, and when
				adminProtected.GET("/audit", perm(constants.Perm_Audit_View), admin.GetAuditLogHandler)

				// complaints from drivers and passengers: assign, note, reply, resolve
				adminProtected.GET("/complaints", perm(constants.Perm_Complaints_View), admin.GetComplaintsHandler)
				adminProtected.GET("/complaint", perm(constants.Perm_Complaints_View), admin.GetComplaintDetailHandler)
				adminProtected.PATCH("/complaint", perm(constants.Perm_Complaints_Manage), admin.UpdateComplaintHandler)
				adminProtected.POST("/complaint/note", perm(constants.Perm_Complaints_Manage), admin.ComplaintNoteHandler)
				adminProtected.POST("/complaint/reply", perm(constants.Perm_Complaints_Manage), admin.ComplaintReplyHandler)

				// pricing, commission, otp rules, app versions and maintenance mode
				adminProtected.GET("/settings", perm(constants.Perm_Settings_View), admin.GetSettingsHandler)
				adminProtected.PUT("/settings", perm(constants.Perm_Settings_Manage), admin.UpdateSettingsHandler)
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
				// the driver's dashboard tab: rides, shift trips, payments, rating, and
				// what is waiting on them
				driverProtected.GET("/dashboard", driver.GetDashboardHandler)
				// the verified badge: ask for it, see where the request stands, take it back
				driverProtected.POST("/verification", driver.ApplyForVerificationHandler)
				driverProtected.POST("/verification/document", driver.UploadVerificationDocumentHandler)
				driverProtected.GET("/verification", driver.GetVerificationHandler)
				driverProtected.DELETE("/verification", driver.WithdrawVerificationHandler)
				driverProtected.DELETE("/delete", driver.DeleteDriverProfileHandler)
				driverProtected.POST("/pin/reset", driver.ChangePinHandler)
				driverProtected.POST("/seat/book", driver.BookSeatHandler)
				driverProtected.DELETE("/seat/book", driver.CancelSeatHandler)
				driverProtected.GET("/bookings", driver.GetBookSeatHandler)
				driverProtected.GET("/ride/requests", passenger.GetRideRequestsHandler)
				driverProtected.GET("/booking/reserve", driver.ReserveSeatHandler)
				// every booking still waiting across the driver's rides, and reserving many
				// at once, which the dashboard's reserve all sends
				driverProtected.GET("/bookings/pending", driver.GetPendingBookingsHandler)
				driverProtected.PATCH("/bookings/reserve", driver.ReserveBookingsHandler)

				// the places a driver follows to hear about ride requests
				driverProtected.GET("/notification/settings", driver.GetNotificationSettingsHandler)
				driverProtected.PUT("/notification/settings", driver.SaveNotificationSettingsHandler)

				// the weekly "post a ride" nudge, on until the driver turns it off
				driverProtected.GET("/notification/weekly-tips", driver.GetWeeklyTipsHandler)
				driverProtected.PUT("/notification/weekly-tips", driver.SaveWeeklyTipsHandler)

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
				vehicleProtected.POST("/picture", driver.UploadVehiclePictureHandler)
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

				// the owner's dashboard tab: members, today's trips, the week, this
				// month's money, the rating, and what is waiting on the owner
				pickDropProtected.GET("/dashboard", pickdrop.GetOwnerDashboardHandler)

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

				// passengers' monthly fees, paid outside the app and tracked here: the
				// owner sets each fee, sees who paid and who owes, confirms or disputes
				// what passengers say they paid, writes down cash handed to them and
				// reminds whoever still owes
				pickDropProtected.PUT("/fees", pickdrop.SetFeesHandler)
				pickDropProtected.GET("/fees", pickdrop.GetFeeRosterHandler)
				pickDropProtected.GET("/fees/passenger", pickdrop.GetPassengerFeesHandler)
				pickDropProtected.POST("/fees/remind", pickdrop.RemindFeesHandler)
				pickDropProtected.POST("/fee/payment", pickdrop.RecordOwnerFeePaymentHandler)
				pickDropProtected.PATCH("/fee/payments", pickdrop.DecideFeePaymentsHandler)

				// what the owner pays drivers, and each driver saying whether it reached them.
				// The owner can take a payment back until the driver answers it.
				pickDropProtected.POST("/driver/payment", pickdrop.RecordDriverPaymentHandler)
				pickDropProtected.DELETE("/driver/payment", pickdrop.WithdrawDriverPaymentHandler)
				pickDropProtected.GET("/driver/payments", pickdrop.GetServiceDriverPaymentsHandler)
				pickDropProtected.GET("/payments/mine", pickdrop.GetMyDriverPaymentsHandler)
				pickDropProtected.PATCH("/payment/acknowledge", pickdrop.AcknowledgePaymentHandler)
			}

			// the chat groups of a Pick & Drop service: its owner, drivers and passengers.
			// What each may do is decided by what they are to the group, and a parent can
			// act as a sub account here as on the passenger routes.
			chatProtected := protected.Group("/chat")
			chatProtected.Use(middleware.Authenticated(), middleware.ActingAs())
			{
				chatProtected.GET("/groups", chat.ListGroupsHandler)
				chatProtected.GET("/group", chat.GetGroupHandler)

				// the chat of a carpool ride: its driver and whoever booked a seat. Messages,
				// reads and the socket are the ones below. It ends with the ride.
				chatProtected.GET("/rides", chat.ListRideChatsHandler)
				chatProtected.GET("/ride", chat.GetRideChatHandler)
				// a passenger who has not booked asks the driver about the ride: a chat of
				// the two of them, text only, which the driver can block
				chatProtected.POST("/ride/inquiry", chat.StartInquiryHandler)
				chatProtected.POST("/ride/inquiry/block", chat.BlockInquiryHandler)

				chatProtected.POST("/group", chat.CreateGroupHandler)
				chatProtected.PATCH("/group", chat.UpdateGroupHandler)
				chatProtected.DELETE("/group", chat.DeleteGroupHandler)

				// asking to join, and the owner deciding who is in
				chatProtected.POST("/group/join", chat.RequestJoinHandler)
				chatProtected.DELETE("/group/join", chat.WithdrawJoinHandler)
				chatProtected.DELETE("/group/leave", chat.LeaveGroupHandler)
				chatProtected.GET("/group/requests", chat.GetJoinRequestsHandler)
				chatProtected.PATCH("/group/requests", chat.DecideJoinRequestsHandler)
				chatProtected.GET("/group/candidates", chat.GetCandidatesHandler)
				chatProtected.POST("/group/members", chat.AddMembersHandler)
				chatProtected.DELETE("/group/member", chat.RemoveMemberHandler)
				chatProtected.POST("/group/shift", chat.LinkShiftHandler)
				chatProtected.DELETE("/group/shift", chat.UnlinkShiftHandler)

				// the conversation. New messages also arrive on the /ws/chat socket.
				chatProtected.GET("/messages", chat.GetMessagesHandler)
				chatProtected.POST("/message", chat.SendMessageHandler)
				chatProtected.DELETE("/message", chat.DeleteMessageHandler)
				chatProtected.POST("/read", chat.MarkReadHandler)

				// polls, which only the owner posts, and the ones saved to post again
				chatProtected.POST("/poll", chat.CreatePollHandler)
				chatProtected.GET("/poll", chat.GetPollHandler)
				chatProtected.PUT("/poll/vote", chat.VoteHandler)
				chatProtected.DELETE("/poll/vote", chat.RetractVoteHandler)
				chatProtected.PATCH("/poll/close", chat.ClosePollHandler)
				chatProtected.POST("/poll/template", chat.SaveTemplateHandler)
				chatProtected.GET("/poll/templates", chat.GetTemplatesHandler)
				chatProtected.DELETE("/poll/template", chat.DeleteTemplateHandler)
			}

			// the recurring shifts of a service, built by its owner and driven by
			// the drivers assigned to them
			shiftProtected := protected.Group("/shift")
			shiftProtected.Use(middleware.RequireRole(constants.Role_Driver))
			{
				shiftProtected.POST("", shift.CreateShiftHandler)
				// a shift built from a chat poll: its voters ride from the stops they picked
				shiftProtected.POST("/from-poll", shift.CreateShiftFromPollHandler)
				shiftProtected.PATCH("", shift.UpdateShiftHandler)
				shiftProtected.DELETE("", shift.DeleteShiftHandler)
				shiftProtected.PUT("/passengers", shift.UpdateShiftPassengersHandler)
				// a term shift's later end date, and the passengers asking to join it
				shiftProtected.PATCH("/extend", shift.ExtendShiftHandler)
				shiftProtected.GET("/joins", shift.GetShiftJoinsHandler)
				shiftProtected.PATCH("/joins", shift.DecideShiftJoinsHandler)
				shiftProtected.GET("", shift.GetServiceShiftsHandler)
				shiftProtected.GET("/detail", shift.GetShiftHandler)
				shiftProtected.GET("/mine", shift.GetDriverShiftsHandler)
				shiftProtected.GET("/history", shift.GetShiftHistoryHandler)
				shiftProtected.GET("/passengers/history", shift.GetPassengerHistoryHandler)
				shiftProtected.GET("/requests", shift.SearchShiftRequestsHandler)

				// a trip as its driver drives it: started, then each stop reached in turn.
				// The driver lists the trips they drive, the owner the trips of the service.
				shiftProtected.POST("/trip/start", shift.StartTripHandler)
				shiftProtected.POST("/trip/reached", shift.ReachStopHandler)
				// the driver marks passengers absent, or travelling again, ahead of the
				// day or while the trip is under way
				shiftProtected.PATCH("/trip/attendance", shift.DriverMarkAttendanceHandler)
				// where the driver is while the trip is under way: their phone sends it, the
				// others on the trip read it here and are sent it over /ws/chat
				shiftProtected.POST("/trip/location", shift.ShareTripLocationHandler)
				shiftProtected.GET("/trip/location", shift.GetTripLocationHandler)
				shiftProtected.GET("/trip", shift.GetTripHandler)
				shiftProtected.GET("/trips", shift.GetDriverTripsHandler)
				shiftProtected.GET("/service/trips", shift.GetServiceTripsHandler)

				// what the owner or the driver tells everybody on a shift
				shiftProtected.POST("/announcement", shift.CreateAnnouncementHandler)
				shiftProtected.GET("/announcements", shift.GetAnnouncementsHandler)
			}

			// everything a signed in passenger can reach
			passengerProtected := protected.Group("/passenger")
			passengerProtected.Use(middleware.RequireRole(constants.Role_Passenger))
			{
				// giving up riding, which leaves the account alone if the same person
				// also drives. It is the signed in passenger's own and never a sub
				// account's, so a sub account is removed through its parent below.
				passengerProtected.DELETE("/delete", passenger.DeletePassengerProfileHandler)

				// a parent account and its sub accounts. These are always the signed in
				// passenger's own, so they sit outside the group a parent acts as a sub
				// account in, and a sub account can never make sub accounts of its own.
				passengerProtected.PUT("/account-type", passenger.SetAccountTypeHandler)
				passengerProtected.GET("/sub-accounts", passenger.GetSubAccountsHandler)
				passengerProtected.POST("/sub-account", passenger.CreateSubAccountHandler)
				passengerProtected.PATCH("/sub-account", passenger.UpdateSubAccountHandler)
				passengerProtected.DELETE("/sub-account", passenger.DeleteSubAccountHandler)
			}

			// What a passenger does in the product. A parent can do every one of these as
			// one of their sub accounts by naming it in the X-Sub-Account header, and the
			// request is then carried out as that sub account.
			passengerActing := protected.Group("/passenger")
			passengerActing.Use(middleware.RequireRole(constants.Role_Passenger), middleware.ActingAs())
			{
				// a passenger joins Pick & Drop services, tells each when they travel, and
				// tells the owner what they paid toward each month's fee, which they can take
				// back until the owner answers it
				passengerActing.GET("/pickdrop/search", pickdrop.SearchServicesHandler)
				passengerActing.GET("/pickdrop", pickdrop.GetPassengerMembershipHandler)
				passengerActing.POST("/pickdrop/request", pickdrop.RequestJoinAsPassengerHandler)
				passengerActing.DELETE("/pickdrop/leave", pickdrop.LeaveServiceAsPassengerHandler)
				passengerActing.GET("/pickdrop/fees", pickdrop.GetMyFeesHandler)
				passengerActing.POST("/pickdrop/fee/payment", pickdrop.RecordFeePaymentHandler)
				passengerActing.DELETE("/pickdrop/fee/payment", pickdrop.WithdrawFeePaymentHandler)
				passengerActing.PUT("/availability", passenger.SetAvailabilityHandler)
				passengerActing.GET("/availability", passenger.GetAvailabilityHandler)

				// the shifts they are on, their trips, still to come and behind them, and
				// their attendance
				passengerActing.GET("/shifts", shift.GetPassengerShiftsHandler)
				passengerActing.GET("/shift/detail", shift.GetPassengerShiftHandler)
				// every shift of the services they belong to, theirs or not, and asking
				// for a seat on a term shift
				passengerActing.GET("/pickdrop/shifts", shift.GetServiceShiftsForPassengerHandler)
				passengerActing.POST("/shift/join", shift.RequestShiftSeatHandler)
				passengerActing.DELETE("/shift/join", shift.WithdrawShiftSeatRequestHandler)
				passengerActing.GET("/shift/joins", shift.GetMyShiftJoinsHandler)
				passengerActing.PATCH("/shift/attendance", shift.MarkAttendanceHandler)
				passengerActing.GET("/shift/trips", shift.GetPassengerTripsHandler)
				passengerActing.GET("/shift/trip", shift.GetPassengerTripHandler)
				passengerActing.GET("/shift/trip/location", shift.GetPassengerTripLocationHandler)
				passengerActing.GET("/shift/announcements", shift.GetPassengerAnnouncementsHandler)

				// rating the driver of a ride they booked, or of a shift trip they travelled
				passengerActing.POST("/ride/rating", passenger.RateRideHandler)
				passengerActing.POST("/shift/rating", shift.RateShiftTripHandler)

				// the requirements they put out for owners to find
				passengerActing.POST("/shift/request", shift.CreateShiftRequestHandler)
				passengerActing.GET("/shift/requests", shift.GetMyShiftRequestsHandler)
				passengerActing.DELETE("/shift/request", shift.DeleteShiftRequestHandler)
			}

			// the agent's own app: who they brought, what they earned and were paid, and
			// writing to support. A blocked agent fails the role check on every one.
			agentProtected := protected.Group("/agent")
			agentProtected.Use(middleware.RequireRole(constants.Role_Agent))
			{
				agentProtected.GET("/me", agent.GetMeHandler)
				agentProtected.GET("/referrals", agent.GetReferralsHandler)
				agentProtected.GET("/earnings", agent.GetEarningsHandler)
				agentProtected.GET("/payments", agent.GetPaymentsHandler)
				agentProtected.GET("/support", agent.GetSupportHandler)
				agentProtected.POST("/support", agent.SendSupportMessageHandler)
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
				userProtected.GET("/notifications", middleware.ActingAs(), general_rest.GetNotificationsHandler)

				// picking up another role, and switching one off without giving it up
				userProtected.GET("/roles", user.GetRolesHandler)

				// their own basic info, their picture, and moving to a new number, which
				// is confirmed through POST /otp/verify with operation UPDATE_MOBILE
				userProtected.PATCH("/info", user.UpdateProfileHandler)
				userProtected.POST("/picture", user.UploadProfilePictureHandler)
				userProtected.DELETE("/picture", user.RemoveProfilePictureHandler)
				userProtected.POST("/mobile", user.ChangeMobileHandler)

				// an ID card, kept for the roles that are allowed to (agents for now)
				userProtected.GET("/id-card", user.GetIDCardHandler)
				userProtected.POST("/id-card", user.SaveIDCardHandler)

				// what a driver or passenger tells the platform, and what comes back
				userProtected.POST("/complaint", user.CreateComplaintHandler)
				userProtected.GET("/complaints", user.GetMyComplaintsHandler)
				userProtected.GET("/complaint", user.GetMyComplaintHandler)
				userProtected.POST("/complaint/message", user.ComplaintFollowUpHandler)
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
	// live chat: a connection that stays open and is sent what happens in its groups
	socket.StartChatHub()
	http.HandleFunc("/ws/chat", socket.ChatSocketHandler)

	logger.LogInfo("Socket server on port"+configuration.ConfigurationData.SocketPort, constants.DEFAULT_SESSION)
	go http.ListenAndServe(fmt.Sprintf(":%s", configuration.ConfigurationData.SocketPort), nil)
}

func setup() {
	monitoring.NewStatsStore()
	httpcall.NewClient()
}
