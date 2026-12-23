package constants

// response message
const (
	// SUCCESS
	Registered_Successfully       = "%v registered successfully"
	Updated_Successfully          = "%v updated successfully"
	Deleted_Successfully          = "%v updated successfully"
	Loggedin_Successfully         = "%s loggedin successfully"
	Loggedout_Successfully        = "%s loggedout successfully"
	Created_Successfully          = "%s created successfully"
	Added_Successfully            = "%s added successfully"
	Request_Received_Successfully = "Your request has been received."
	SENT_OTP_Successfully         = "OTP has been sent to your registered number"
	Success                       = "Success"
	Success_Info                  = "%s successfully"

	// ERROR
	Registeration_Failed    = "Failed to register %s"
	Update_Failed           = "Failed to update %s"
	DELETE_Failed           = "Failed to update %s"
	Creation_Failed         = "Failed to create %s"
	Missing_Data            = "%v is missing"
	Invalid_Data            = "%v is invalid"
	Markup_Not_Allowed      = "%v cannot contain < or >"
	Not_Pakistani_Number    = "Only Pakistani mobile numbers (+92) can register"
	Shift_Start_Too_Far     = "A shift can start at most %d days from today"
	Failed_To_Do_Job        = "Failed to %s"
	Login_Failed            = "Login failed, please use correct credentials"
	Unable_To_Do_Job        = "Unable to %s"
	Driver_Not_Found        = "Unknown driver"
	Vehicle_Not_Found       = "vehicle details are invalid"
	Ride_Not_Found          = "There are no rides available"
	Invalid_Password        = "Invalid password"
	Invalid_Session         = "Invalid session"
	Invalid_Credentials     = "Invalid mobile number or password"
	Too_Many_Attempts       = "Too many attempts, please try again later"
	General_Error           = "Error occured please, try again later"
	Unknown_Error           = "Something went wrong, Please try again later"
	Operation_Not_Permitted = "Operation is not permitted"
	Permission_Denied       = "Your admin role is not allowed to do this"
	Unverified_Driver       = "Unverified driver"
	Perform_this_operation  = "Perform this operation"
	General_Unknown         = "Unknown %s"
	Not_Found               = "%s not found"
	Same_Start_End_Location = "start location and end location cannot be the same"

	// identity errors
	User_Not_Found            = "Unknown user"
	Already_Registered        = "This account is already registered as a %s"
	Mobile_Already_Registered = "This mobile number already has an account. Sign in with it to add this role, or use the password of the account it belongs to"
	Role_Not_Held             = "This account is not a %s"
	Role_Suspended            = "The %s role on this account is suspended. Contact support to have it restored"
	Registration_In_Progress  = "A code has already been sent to this number. Enter it, sign in with the password you registered with, or try again in %d minutes"
	Role_Not_Self_Registrable = "A %s account cannot be registered this way"
	Last_Role                 = "This is the only role on the account, deleting it deletes the account"
	Last_Active_Role          = "This is the only thing your account can still do, so switching it off would lock you out. Delete the account instead if that is what you want"
	Role_Needs_Mobile         = "A %s account needs a mobile number, and this account has none"

	// ride share capacity errors
	Ride_Seats_Exceed_Vehicle = "Number of seats cannot be more than the vehicle's %d seat(s)"
	Ride_Seats_Below_Booked   = "Number of seats cannot be less than the %d seat(s) already booked"
	Ride_Clash                = "%s already has a ride from %s to %s"
	Ride_Series_Overlap       = "The rides of this series would overlap each other on %s, each ride has to end before the next one starts"
	Ride_Has_Ended            = "This ride has already ended and cannot be made active again"
	Ride_Edit_Too_Late        = "A ride can only be changed until %d minutes before it starts"
	Ride_Edit_Closed          = "A closed ride cannot be changed"
	Image_Required            = "A picture is required"
	Image_Too_Large           = "The picture can be at most %d MB"
	Image_Invalid             = "The picture must be a JPEG, PNG or WebP image"
	Mobile_Same_As_Current    = "That is already your mobile number"
	Mobile_Change_Sub_Account = "A sub account uses its parent's mobile number"
	Mobile_Change_Expired     = "This mobile number change has expired, ask for a new code"
	Rides_Have_Bookings       = "%s %d upcoming ride(s) with seats booked, unbook those riders or let the rides finish first"
	Ride_Template_Not_Found   = "Ride template not found"
	Ride_Not_Bookable         = "This ride cannot be booked, it is full, no longer available or the code is wrong"
	Ride_Not_Bookable_Driver  = "This ride cannot be booked, it is full or no longer available"
	Ride_Code_Locked          = "Too many wrong codes were tried on this ride, so booking it with a code is paused for a while. Ask the driver to book your seat, or try again later"

	// the place search engine could not be reached or refused the search
	Place_Search_Unavailable = "Place search is not available right now, please try again shortly"

	// sub account errors
	Not_Parent_Account     = "Only a parent account can have sub accounts, turn the parent account type on first"
	Account_Type_Invalid   = "Unknown account type"
	Sub_Account_Not_Found  = "Sub account not found"
	Sub_Account_Limit      = "A %s account can have at most %d sub accounts"
	Sub_Account_Name_Taken = "You already have a sub account called %s"
	Has_Sub_Accounts       = "Remove the sub accounts before turning the parent account type off"
	Sub_Account_Cannot_Do  = "A sub account cannot do this, it is managed by its parent"

	// pick & drop errors
	Passenger_Not_Found             = "Unknown passenger"
	Service_Not_Found               = "Pick & Drop service not found"
	Request_Not_Found               = "Request not found"
	Advertisement_Not_Found         = "Advertisement not found"
	Not_Service_Owner               = "Only the owner of a Pick & Drop service can do this"
	Not_Service_Member              = "You are not a member of a Pick & Drop service"
	Already_Owns_Service            = "You own a Pick & Drop service, so you cannot start or join another one"
	Already_In_Service              = "You already belong to a Pick & Drop service, leave it first"
	Pending_Service_Request         = "You already have a pending Pick & Drop request, withdraw it first"
	Owner_Cannot_Leave              = "The owner cannot leave their own Pick & Drop service, disable it instead"
	Owner_Cannot_Give_Up_Driving    = "You own an active Pick & Drop service, disable it before you stop driving"
	Vehicle_Already_In_Service      = "Vehicle %s is already offered to a Pick & Drop service"
	Vehicle_Not_In_Service          = "This vehicle is not part of your Pick & Drop service"
	Driver_Not_In_Service           = "This driver is not an approved driver of your Pick & Drop service"
	Passenger_Not_In_Service        = "%s is not an approved passenger of your Pick & Drop service"
	Advertisement_Limit             = "%d Pick & Drop vehicle(s) with seats set allow %d advertisement(s), delete one or add a vehicle first"
	Service_Has_Active_Shifts       = "This Pick & Drop service still has %d active shift(s), delete them first"
	On_Active_Shifts                = "%s still assigned to %d active shift(s), remove that assignment first"
	Request_Already_Decided         = "This request is already %s"
	Only_Approved_Removable         = "Only an approved member can be removed"
	Vehicle_Driver_Not_Approved     = "Approve the driver of vehicle %s before the vehicle itself"
	Vehicles_Join_Needs_Vehicle     = "Joining with vehicles only needs at least one vehicle on offer"
	Last_Vehicle_Of_Vehicles_Member = "You joined with vehicles only, so your last vehicle cannot be taken out, leave the service instead"
	Driver_Vehicles_Only            = "%s joined your Pick & Drop service with vehicles only and cannot drive a shift"

	// shift errors
	Shift_Not_Found                     = "Shift not found"
	Shift_Trip_Under_Way                = "This shift has a trip under way, it can be deleted once the trip ends"
	Vehicle_Seats_Missing               = "Vehicle %s must have its number of seats set before it can be used for a shift"
	Vehicle_Capacity_Exceeded           = "Vehicle %s has %d seat(s), it cannot carry %d passenger(s)"
	Resource_Shift_Clash                = "%s is already on the shift %q on %s from %s to %s"
	Resource_Shift_Clash_Passenger_Hint = ", ask them to clear their schedule for that time before adding them here"
	Resource_Ride_Clash                 = "%s already has a ride from %s to %s that overlaps this shift"
	Not_Shift_Driver                    = "You are not the driver of this shift"
	Not_Shift_Passenger                 = "You are not a passenger of this shift"
	Not_An_Occurrence                   = "This shift does not run on %s"
	Occurrence_Started                  = "This trip has already started"

	// trip tracking
	Trip_Not_Started    = "This trip has not been started, start it first"
	Trip_In_Transit     = "This trip is already under way"
	Trip_Completed      = "This trip is already completed"
	Trip_Missed         = "This trip was never started and has been closed as missed"
	Trip_Too_Early      = "This trip can be started from %s"
	Replacement_Busy    = "%s is on another trip that is under way, so it cannot take over this one"
	Trip_Driver_Busy    = "You are still on the trip of the shift %s, finish it first"
	Trip_Vehicle_Busy   = "Vehicle %s is still on the trip of the shift %s, it has to be finished first"
	Trip_Date_Too_Far   = "Trips can be looked up at most %d days ahead"
	Stop_Already_Passed = "Stop %d has already been passed, a trip only moves forward"
	Stop_Has_Passengers = "Mark stop %d (%s) first, %d passenger(s) travel from it today"
	Not_Shift_Announcer = "Only the owner or the driver of this shift can make an announcement"
	Not_On_Trip         = "Not travelling on this trip: %s"
	Stop_Gone_Past      = "Stop %d (%s) was gone past without them, so they cannot travel on this trip any more"

	// driver rating errors
	Rating_Already_Given         = "You have already rated the driver of this trip"
	Rating_Trip_Not_Started      = "A trip can only be rated once it has started"
	Rating_Not_On_Ride           = "You did not book a seat on this ride"
	Rating_Not_Travelled         = "Only a passenger who travelled on this trip can rate its driver"
	Rating_Driver_Gone           = "The driver of this trip is no longer available to be rated"
	Term_Shift_Needs_End_Date    = "A term shift needs an end date"
	Term_Shift_Too_Long          = "A term shift cannot run more than %d days from today"
	Not_A_Term_Shift             = "Only a term shift can be extended or asked to join"
	Extend_Not_Later             = "The new end date has to be later than the current one, %s"
	Term_Cannot_Be_Open_Ended    = "A term shift always has an end date"
	Not_Shift_Service_Member     = "You are not a member of this shift's service"
	Join_Already_Pending         = "You already have a request waiting on this shift"
	Join_Shift_Full              = "This shift has no free seat"
	Join_Request_Not_Found       = "Join request not found"
	Join_Request_Decided         = "This request was already %s"
	Shift_In_The_Past            = "A shift cannot start in the past"
	Shift_Not_Active             = "This shift is %s and can no longer be changed"
	Passenger_Not_On_Shift       = "Passenger %s is not on this shift"
	Passenger_Already_On         = "%s is already on this shift"
	End_Date_In_The_Past         = "The end date of a shift cannot be in the past"
	Driver_Cannot_Ride_Own_Shift = "%s is driving this shift, so they cannot also take one of its passenger seats"

	// fee and driver payment errors
	Payment_Not_Found          = "Payment not found"
	Payment_Already_Decided    = "This payment is already %s"
	Payment_Already_Received   = "You have already said you received this payment"
	Payment_Already_Missing    = "You have already said this payment did not reach you"
	Payment_Withdrawn          = "This payment was withdrawn"
	Payment_Not_Withdrawable   = "This payment is already %s, so it can no longer be withdrawn"
	Payment_In_The_Future      = "paidAt cannot be in the future"
	Fee_Month_Too_Far          = "A fee can be paid at most one month ahead, for %s"
	Fee_Month_Not_Member       = "%s was not a passenger of this Pick & Drop service in %s"
	Fee_Never_Member           = "You have never been a passenger of this Pick & Drop service"
	Fee_Passenger_Never_Member = "%s has never been a passenger of your Pick & Drop service"
	Fee_Reminder_Future_Month  = "Reminders can only be sent for this month or a month before it"
	Fee_Reminder_Too_Soon      = "Passengers were already reminded about %s in the last %d hours"
	Payment_Driver_Not_Member  = "This driver has never been a driver of your Pick & Drop service"
	Payment_To_Self            = "You cannot record a payment to yourself"
)

// keys
const (
	Sessoin_KEY        = "session"
	Operaion_KEY       = "operation"
	User_KEY           = "user_id"
	Vehicle_KEY        = "vehicle_id"
	Pin_Key            = "pin"
	Encrypted_User_KEY = "encrypted_user_id"
	Roles_KEY          = "roles"
	Acting_Role_KEY    = "acting_role"
	// Admin_Role_KEY is the console role of the admin making the request
	Admin_Role_KEY = "admin_role"
	// Parent_User_KEY is the signed in parent while they act as one of their sub
	// accounts, in which case User_KEY holds the sub account
	Parent_User_KEY        = "parent_user_id"
	Role_Key               = "role"
	Page_Key               = "page"
	Start_Time_Key         = "start_time"
	Extimated_End_Time_Key = "estimated_end_time"
	Start_Loc_Key          = "start_location"
	End_Loc_Key            = "end_location"
	Search_Loc_Key         = "search"
	Status_Key             = "status"
	Kind_Key               = "kind"
	Ride_Key               = "ride_id"
	Ride_Request_Key       = "request_id"
	Seat_Key               = "seat_id"
	Booking_Key            = "booking_id"
	Ride_Template_Key      = "ride_template_id"
	Language_Key           = "lang"
	Type_Key               = "type"
	Shift_Key              = "shift_id"
	Service_Key            = "service_id"
	Request_Key            = "request_id"
	Advertisement_Key      = "advertisement_id"
	Day_Of_Week_Key        = "day_of_week"
	Days_Of_Week_Key       = "days_of_week"
	Date_Key               = "date"
	Start_Date_Key         = "start_date"
	End_Date_Key           = "end_date"
	End_Time_Key           = "end_time"
	Exclude_Shift_Key      = "exclude_shift_id"
	Driver_Key             = "driver_id"
	Passenger_Key          = "passenger_id"
	Admin_Key              = "admin_id"
	Vehicle_Key            = "vehicle_id"
	Complaint_Key          = "complaint_id"
	Approch_Key            = "approch_id"
	Announcement_Key       = "announcement_id"
	Broadcast_Key          = "broadcast_id"
	Month_Key              = "month"
	Payment_Key            = "payment_id"
)

// ride status
const (
	Ride_Status_Active   = "active"
	Ride_Status_InActive = "inactive"
	Ride_Status_All      = "all"
)

const (
	Status_Active   = "active"
	Status_InActive = "inactive"
	// what an admin can put a vehicle in besides active: it stays on file but is not
	// offered for rides or shifts, and its driver cannot switch it back on
	Vehicle_Status_Blocked    = "blocked"
	Vehicle_Status_Restricted = "restricted"
	Status_PendingApproval    = "pending"
)

// notification titles
const (
	NOTIFICATION_TITLE_RIDE_CREATION  = "Ride Created"
	NOTIFICATION_TITLE_PIN_CREATION   = "Pin Created"
	NOTIFICATION_TITLE_RIDE_BOOKED    = "Ride Booked"
	NOTIFICATION_TITLE_RIDE_ON_HOLD   = "Ride On Hold"
	NOTIFICATION_TITLE_SERIES_ENDING  = "Recurring Ride Ending"
	NOTIFICATION_TITLE_WEEKLY_TIP     = "Fill Your Empty Seats"
	NOTIFICATION_TITLE_SEAT_CANCELLED = "Seat Cancelled"
	NOTIFICATION_TITLE_RIDE_CODE_LOCK = "Ride Code Paused"
	NOTIFICATION_TITLE_SMS_TO_SERVICE = "SathSawari sent an OTP"

	NOTIFICATION_TITLE_PICKDROP_REQUEST  = "New Pick & Drop Request"
	NOTIFICATION_TITLE_PICKDROP_DECISION = "Pick & Drop Request Update"
	NOTIFICATION_TITLE_PICKDROP_UPDATE   = "Pick & Drop Update"
	NOTIFICATION_TITLE_SHIFT_CREATED     = "Shift Scheduled"
	NOTIFICATION_TITLE_SHIFT_UPDATED     = "Shift Updated"
	NOTIFICATION_TITLE_SHIFT_DELETED     = "Shift Cancelled"
	NOTIFICATION_TITLE_SHIFT_ASSIGNED    = "Shift Assigned"
	NOTIFICATION_TITLE_SHIFT_PASSENGER   = "Shift Seat Update"
	NOTIFICATION_TITLE_SHIFT_ABSENCE     = "Passenger Attendance"
	NOTIFICATION_TITLE_SHIFT_REMINDER    = "Shift Starting Soon"

	NOTIFICATION_TITLE_SHIFT_ENDING        = "Shift Ending Soon"
	NOTIFICATION_TITLE_SHIFT_EXTENDED      = "Shift Extended"
	NOTIFICATION_TITLE_TRIP_TAKEOVER       = "Take Over A Trip"
	NOTIFICATION_TITLE_TRIP_HANDED_OVER    = "Your Trip Has A New Driver"
	NOTIFICATION_TITLE_SHIFT_JOIN_REQUEST  = "New Shift Join Request"
	NOTIFICATION_TITLE_SHIFT_JOIN_DECISION = "Shift Join Request Update"

	NOTIFICATION_TITLE_SHIFT_TRIP_STARTED   = "Trip Started"
	NOTIFICATION_TITLE_SHIFT_STOP_NEXT      = "Driver On The Way"
	NOTIFICATION_TITLE_SHIFT_STOP_REACHED   = "Driver Has Arrived"
	NOTIFICATION_TITLE_SHIFT_TRIP_COMPLETED = "Trip Completed"
	NOTIFICATION_TITLE_SHIFT_TRIP_MISSED    = "Trip Missed"
	NOTIFICATION_TITLE_SHIFT_ANNOUNCEMENT   = "Shift Announcement"

	NOTIFICATION_TITLE_FEE_PAID          = "Fee Paid"
	NOTIFICATION_TITLE_FEE_CONFIRMED     = "Fee Confirmed"
	NOTIFICATION_TITLE_FEE_DISPUTED      = "Fee Not Received"
	NOTIFICATION_TITLE_FEE_RECORDED      = "Fee Recorded"
	NOTIFICATION_TITLE_FEE_REMINDER      = "Fee Reminder"
	NOTIFICATION_TITLE_DRIVER_PAID       = "Payment Recorded"
	NOTIFICATION_TITLE_PAYMENT_RECEIVED  = "Payment Received"
	NOTIFICATION_TITLE_PAYMENT_MISSING   = "Payment Not Received"
	NOTIFICATION_TITLE_FEE_WITHDRAWN     = "Fee Payment Withdrawn"
	NOTIFICATION_TITLE_PAYMENT_WITHDRAWN = "Payment Withdrawn"

	NOTIFICATION_TITLE_VERIFICATION = "Verification Update"
)

// notification message
const (
	NOTIFICATION_MESSAGE_RIDE_CREATION               = "You have created a ride"
	NOTIFICATION_MESSAGE_PIN_CREATION                = "Please remember your secure PIN “%s” for future operations in the app"
	NOTIFICATION_MESSSGE_RIDE_BOOKED_DRIVER          = "%v seat(s) booked for vehicle %s."
	NOTIFICATION_MESSAGE_SEAT_CANCELLED_BY_PASSENGER = "%s cancelled %v seat(s) on your ride with vehicle %s."
	NOTIFICATION_MESSAGE_SEAT_CANCELLED_BY_DRIVER    = "The driver cancelled your %v seat(s) on the ride from %s to %s on %s."
	NOTIFICATION_MESSAGE_SERIES_ENDING_TOMORROW      = "Your recurring ride from %s to %s ends tomorrow. Post a new ride so your passengers can keep booking with you."
	NOTIFICATION_MESSAGE_SERIES_ENDING_TODAY         = "Your recurring ride from %s to %s ends today and you have not posted a new ride yet. Post one now so you do not miss out on passengers."
	NOTIFICATION_MESSAGE_WEEKLY_TIP                  = "Post a ride on SathSawari to get more passengers and save money by sharing your trip costs. You can turn these tips off in your notification settings."
	NOTIFICATION_MESSAGE_RIDE_ON_HOLD                = "Your ride from %s to %s on %s is on hold, its driver cannot drive on SathSawari at the moment"
	NOTIFICATION_MESSAGE_RIDE_CODE_LOCK              = "%d wrong codes were tried on your ride with vehicle %s, so riders cannot book it with the code for up to %d minutes. You can still book riders yourself"
	NOTIFICATION_MESSAGE_PIN_UPDATED                 = "Your pin has been updated, Please do not share it with anyone"
	NOTIFICATION_MESSAGE_SMS_TO_SERVICE              = "<#> Sathsawari verification code: %s. Do not share this code with anyone.\n%s"

	// pick & drop membership notifications
	NOTIFICATION_MESSAGE_PICKDROP_JOIN_REQUEST     = "%s has asked to join %s as a %s"
	NOTIFICATION_MESSAGE_PICKDROP_VEHICLE_OFFER    = "%s has offered %d vehicle(s) to %s"
	NOTIFICATION_MESSAGE_PICKDROP_APPROVED         = "Your request to join %s has been approved"
	NOTIFICATION_MESSAGE_PICKDROP_REJECTED         = "Your request to join %s has been rejected"
	NOTIFICATION_MESSAGE_PICKDROP_REMOVED          = "You have been removed from %s"
	NOTIFICATION_MESSAGE_PICKDROP_VEHICLE_APPROVED = "Vehicle %s has been approved for %s"
	NOTIFICATION_MESSAGE_PICKDROP_VEHICLE_REJECTED = "Vehicle %s has been rejected for %s"
	NOTIFICATION_MESSAGE_PICKDROP_VEHICLE_REMOVED  = "Vehicle %s has been removed from %s"
	NOTIFICATION_MESSAGE_PICKDROP_VEHICLE_LEFT     = "%s has taken vehicle %s out of %s"
	NOTIFICATION_MESSAGE_PICKDROP_LEFT             = "%s has left %s"
	NOTIFICATION_MESSAGE_PICKDROP_WITHDRAWN        = "%s has withdrawn their request to join %s"
	NOTIFICATION_MESSAGE_PICKDROP_CLOSED           = "%s has been closed by its owner"

	// shift notifications
	NOTIFICATION_MESSAGE_SHIFT_PASSENGER_ADDED    = "You have been added to the shift %s of %s (%s). You are picked from %s at %s. Driver %s, vehicle %s."
	NOTIFICATION_MESSAGE_SHIFT_PASSENGER_REMOVED  = "You have been removed from the shift %s of %s."
	NOTIFICATION_MESSAGE_SHIFT_PASSENGER_MOVED    = "Your stop on the shift %s of %s is now %s at %s."
	NOTIFICATION_MESSAGE_SHIFT_DRIVER_ASSIGNED    = "You are driving the shift %s of %s (%s) from %s to %s with vehicle %s."
	NOTIFICATION_MESSAGE_SHIFT_DRIVER_UNASSIGNED  = "You are no longer driving the shift %s of %s."
	NOTIFICATION_MESSAGE_SHIFT_ENDING             = "The shift %s of %s ends on %s with %d passenger(s) on it. Extend it to keep it running."
	NOTIFICATION_MESSAGE_TRIP_TAKEOVER            = "The trip of the shift %s of %s is under way and has been handed to you, vehicle %s. Open it to carry on marking the stops."
	NOTIFICATION_MESSAGE_TRIP_HANDED_OVER         = "Your trip on the shift %s of %s carries on with driver %s (%s) in vehicle %s."
	NOTIFICATION_MESSAGE_TRIP_RELEASED            = "You are no longer driving the trip of the shift %s of %s, it has been handed to someone else."
	NOTIFICATION_MESSAGE_SHIFT_EXTENDED           = "The shift %s of %s now runs until %s instead of %s."
	NOTIFICATION_MESSAGE_SHIFT_JOIN_REQUEST       = "%s asked for a seat on the shift %s of %s, boarding at %s at %s."
	NOTIFICATION_MESSAGE_SHIFT_JOIN_REJECTED      = "Your request for a seat on the shift %s of %s was declined."
	NOTIFICATION_MESSAGE_SHIFT_UPDATED            = "The shift %s of %s now runs %s from %s to %s. Driver %s, vehicle %s."
	NOTIFICATION_MESSAGE_SHIFT_PASSENGERS_CHANGE  = "The passengers of the shift %s of %s have changed, %d of %d seat(s) are now taken."
	NOTIFICATION_MESSAGE_SHIFT_DELETED            = "The shift %s of %s has been cancelled."
	NOTIFICATION_MESSAGE_SHIFT_ABSENT             = "%s will be absent from the shift %s on %s (%s at %s)."
	NOTIFICATION_MESSAGE_SHIFT_PRESENT            = "%s will travel on the shift %s on %s after all (%s at %s)."
	NOTIFICATION_MESSAGE_SHIFT_MARKED_ABSENT      = "Your driver %s marked you absent from the shift %s on %s (%s at %s)."
	NOTIFICATION_MESSAGE_SHIFT_MARKED_PRESENT     = "Your driver %s marked you as travelling on the shift %s on %s (%s at %s)."
	NOTIFICATION_MESSAGE_SHIFT_DRIVER_ABSENT      = "Driver %s marked %d passenger(s) absent from the shift %s on %s: %s."
	NOTIFICATION_MESSAGE_SHIFT_DRIVER_PRESENT     = "Driver %s marked %d passenger(s) as travelling on the shift %s on %s: %s."
	NOTIFICATION_MESSAGE_SHIFT_REMINDER_DRIVER    = "Your shift %s of %s starts at %s from %s with vehicle %s."
	NOTIFICATION_MESSAGE_SHIFT_REMINDER_RIDER     = "Your shift %s of %s starts at %s. Be at %s by %s. Driver %s, vehicle %s."
	NOTIFICATION_MESSAGE_SHIFT_VEHICLE_ASSIGNED   = "Your vehicle %s is on the shift %s of %s (%s) from %s to %s, driven by %s."
	NOTIFICATION_MESSAGE_SHIFT_VEHICLE_UNASSIGNED = "Your vehicle %s is no longer on the shift %s of %s."

	// trip tracking notifications
	NOTIFICATION_MESSAGE_SHIFT_TRIP_STARTED        = "%s has started the trip of the shift %s, vehicle %s. Your stop is %s at %s."
	NOTIFICATION_MESSAGE_SHIFT_TRIP_STARTED_NEXT   = "%s has started the trip of the shift %s and is coming to your stop %s next, vehicle %s."
	NOTIFICATION_MESSAGE_SHIFT_STOP_NEXT           = "%s has left %s and is coming to your stop %s next, shift %s, vehicle %s."
	NOTIFICATION_MESSAGE_SHIFT_STOP_REACHED        = "%s has reached your stop %s, shift %s, vehicle %s."
	NOTIFICATION_MESSAGE_SHIFT_TRIP_STARTED_OWNER  = "%s started the trip of the shift %s on %s at %s."
	NOTIFICATION_MESSAGE_SHIFT_TRIP_COMPLETED      = "%s completed the trip of the shift %s on %s at %s."
	NOTIFICATION_MESSAGE_SHIFT_TRIP_AUTO_COMPLETED = "The trip of the shift %s on %s was closed automatically, %s started it but never marked the last stop."
	NOTIFICATION_MESSAGE_SHIFT_TRIP_MISSED         = "The trip of the shift %s on %s, %s to %s, was never started by %s."
	NOTIFICATION_MESSAGE_SHIFT_ANNOUNCEMENT_OWNER  = "%s, owner of %s, about the shift %s: %s"
	NOTIFICATION_MESSAGE_SHIFT_ANNOUNCEMENT_DRIVER = "%s, driver of the shift %s: %s"

	// fees a passenger pays a service, and what its owner pays a driver
	NOTIFICATION_MESSAGE_FEE_PAID             = "%s says they paid %s for %s."
	NOTIFICATION_MESSAGE_FEE_CONFIRMED        = "%s confirmed your payment of %s for %s."
	NOTIFICATION_MESSAGE_FEE_DISPUTED         = "%s says your payment of %s for %s was not received."
	NOTIFICATION_MESSAGE_FEE_RECORDED         = "%s recorded your payment of %s for %s."
	NOTIFICATION_MESSAGE_FEE_REMINDER         = "Your %s fee for %s is still due."
	NOTIFICATION_MESSAGE_FEE_REMINDER_PARTIAL = "%s of your %s fee for %s is still due."
	NOTIFICATION_MESSAGE_DRIVER_PAID          = "%s recorded a payment of %s to you on %s."
	NOTIFICATION_MESSAGE_PAYMENT_RECEIVED     = "%s confirmed receiving the %s you paid on %s."
	NOTIFICATION_MESSAGE_PAYMENT_MISSING      = "%s says they did not receive the %s you paid on %s."
	NOTIFICATION_MESSAGE_FEE_WITHDRAWN        = "%s withdrew the payment of %s they said they made for %s."
	NOTIFICATION_MESSAGE_PAYMENT_WITHDRAWN    = "%s withdrew the payment of %s they recorded to you on %s."

	// verification
	NOTIFICATION_MESSAGE_VERIFICATION_APPROVED = "You are now a verified %s. The verified badge shows next to your name."
	NOTIFICATION_MESSAGE_VERIFICATION_REJECTED = "Your verification request was not approved: %s"
	NOTIFICATION_MESSAGE_VERIFICATION_REVOKED  = "Your verified badge was removed: %s"
)

// Verification is the badge somebody earns in a role once SathSawari has checked them.
// A request is made for a kind of verification in a role and answered by an admin.
// Today there is one kind, identity, which an admin approves by hand; the day documents
// are checked (kyc) it is one more kind in VerificationKinds, and the request already
// has the column to carry them.
const (
	Verification_Kind_Identity = "identity"

	Verification_Status_Pending   = "pending"
	Verification_Status_Approved  = "approved"
	Verification_Status_Rejected  = "rejected"
	Verification_Status_Withdrawn = "withdrawn"
	// the badge was taken back after it was granted
	Verification_Status_Revoked = "revoked"
	Verification_Status_All     = "all"

	Verification_Action_Approve = "approve"
	Verification_Action_Reject  = "reject"
	Verification_Action_Revoke  = "revoke"

	Verification_Note_Max_Len = 300

	Verification_Already_Verified = "You are already verified"
	Verification_Already_Pending  = "You already have a verification request waiting for an answer"
	Verification_No_Open_Request  = "There is no verification request waiting to attach a document to"
	Verification_Too_Many_Docs    = "A verification request carries up to %d documents"
	Verification_Max_Documents    = 5
	Media_KYC                     = "kyc"
	Verification_Not_Open         = "This verification request was not found or has already been answered"
	Verification_Not_Approved     = "Only an approved verification can be revoked"
	Verification_Note_Required    = "A reason is needed to reject or revoke a verification"
)

// VerificationKinds says which kinds of verification exist and the roles that may ask
// for each one. Adding a kind, kyc for instance, is one more entry here.
var VerificationKinds = map[string][]string{
	Verification_Kind_Identity: {Role_Driver},
}

// VerificationKindAllowed says whether a role may ask for a kind of verification.
func VerificationKindAllowed(kind, role string) bool {
	for _, allowed := range VerificationKinds[kind] {
		if allowed == role {
			return true
		}
	}

	return false
}

// genders
const (
	Gender_Male   = "male"
	Gender_Female = "female"
	Production    = "production"
)

// data
const (
	Postgress_PK_Size         = 2730
	MOBILE_NUMBER_QUERY       = "mobile_number"
	OTP_OPERATION             = "otp_operation"
	FIREBASE_CREDENTIALS_JSON = "FIREBASE_CREDENTIALS_JSON"
)

// limits
const (
	Name_Min_Len              = 3
	Name_Max_Len              = 128
	Username_Min_Len          = 5
	Username_Max_Len          = 50
	Password_Min_Len          = 8
	Password_Max_Len          = 20
	Long_Password_Min_Len     = 8
	Long_Password_Max_Len     = 70
	Pin_Len                   = 6
	VehicleNumber_Min_Len     = 1
	VehicleNumber_Max_Len     = 20
	VehicleInfo_Min_Len       = 1
	VehicleInfo_Max_Len       = 200
	MobileNumber_Min_Len      = 7
	MobileNumber_Max_Len      = 15
	Page_Min_Value            = 1
	Page_Max_Value            = 1000
	Number_Of_Seats_Min_Value = 1
	Number_Of_Seats_Max_Value = 80
	RouteDetails_Min_Len      = 3
	RouteDetails_Max_Len      = 200
	RoutePoints_Max_Len       = 5
	Fare_Min_Len              = 0
	Fare_Max_Len              = 1000000
	Rating_Min_Value          = 1
	Rating_Max_Value          = 5
	Rating_Comment_Max_Len    = 300
	General_Min_Len           = 1
	General_Max_Len           = 50
	Email_Min_Len             = 6
	Email_Max_Len             = 254
	Message_Min_Len           = 5
	Message_Max_Len           = 500
	OTP_Min_Len               = 6
	OTP_Max_Len               = 6
	Max_Start_Date_Gap        = 30
	Max_End_Date_Gap          = 2
	Max_Daily_Frequency       = 30
	Max_Weekly_Frequency      = 4
	Max_Monthly_Frequency     = 3

	Ride_Cancel_Min_Hours_Before_Start = 2
	// a driver may change a ride's time or places until this long before it starts
	Ride_Edit_Min_Minutes_Before_Start = 30
	// largest picture accepted, in megabytes, and the longest side in pixels
	Image_Max_MB     = 5
	Image_Max_Pixels = 8000

	// pick & drop and shift limits
	Service_Name_Min_Len            = 3
	Service_Name_Max_Len            = 200
	Title_Min_Len                   = 3
	Title_Max_Len                   = 100
	Description_Max_Len             = 500
	Location_Min_Len                = 1
	Location_Max_Len                = 200
	Bulk_Request_Max_Len            = 100
	Day_Of_Week_Min_Value           = 1
	Day_Of_Week_Max_Value           = 7
	Advertisement_Locations_Min_Len = 2
	Advertisement_Locations_Max_Len = 10
	Advertisements_Per_Vehicle      = 2
	Shift_Request_Locations_Min_Len = 2
	Shift_Request_Locations_Max_Len = 10
	Availability_Locations_Max_Len  = 6
	Shift_Locations_Min_Len         = 2
	Shift_Locations_Max_Len         = 20
	Shift_Reminder_Minutes          = 15
	Occurrence_Backfill_Days        = 1
	// the ride notices (series ending, weekly tip) go out from this hour of the business
	// day, so nobody is woken by one, and the weekly tip is sent to at most this many
	// drivers a tick so a first run does not flood the notification channel
	Ride_Notice_From_Hour    = 9
	Weekly_Tip_Days          = 7
	Weekly_Tip_Batch_Size    = 500
	Series_Notice_Day_Before = "day_before"
	Series_Notice_Same_Day   = "same_day"
	// trips are written a week ahead, which is what the upcoming trip lists show
	Occurrence_Horizon_Days = 7
	// a driver may start a trip this long before its start time, and a trip nobody
	// finished is closed this long after its end time: one never started is missed,
	// one started but never brought to its last stop is completed for its driver
	Trip_Start_Early_Minutes = 60
	Trip_Close_Grace_Minutes = 120
	// how far ahead a passenger can say they will or will not travel. Marking a date
	// writes that trip, so it is kept to a season rather than to any date at all.
	Attendance_Horizon_Days = 90
	// the most passengers a driver marks in one call
	Max_Bulk_Attendance = 100
	// how long a registration waiting on its code belongs to the password that started it
	Registration_Claim_Minutes = 15
	Shift_Requests_Max_Open    = 5
	Past_Services_Listed       = 20
	Rejoin_Cooldown_Days       = 7
	// a shift may be set up at most this many days before its first day
	Shift_Max_Start_Days = 90

	// fees and driver payments are whole rupees, with an optional short note
	Payment_Amount_Min   = 1
	Payment_Amount_Max   = 10000000
	Payment_Note_Max_Len = 200
	// an owner reminds the passengers still owing for a month at most once in this long
	Fee_Reminder_Cooldown_Hours = 24
)

const (
	// the dial code a new account's number must carry
	Registration_Dial_Code = "+92"
	DateTimeLayout         = "2006-01-02 15:04:05"

	// a pick & drop schedule is a calendar date plus a wall clock time in the
	// business time zone, kept as sortable strings the same way rides keep theirs
	Date_Layout            = "2006-01-02"
	Clock_Layout           = "15:04"
	Minute_Datetime_Layout = "2006-01-02 15:04"
	// the month a fee is paid for
	Month_Layout = "2006-01"
)

// There is one kind of signed in token now. It says who the holder is and which
// roles they hold, so a person who drives and rides signs in once instead of twice,
// and a role added later needs no token type of its own.
const (
	USER_TOKEN    = "user_token"
	OPEN_TOKEN    = "open_token"
	NO_TOKEN_TYPE = "no_token_type" // such token whose type dont matter
)

// The hats a user can wear. Every one of them is a row in user_roles and, where it
// has anything of its own, a table beside driver_profiles. Adding one here and in
// NewRole is the whole of what the platform needs to know about it.
const (
	Role_Driver    = "driver"
	Role_Passenger = "passenger"
	Role_Admin     = "admin"
	// Role_Agent is somebody who brings drivers and passengers to the platform and is
	// paid for it. An admin makes the account, nobody registers as one.
	Role_Agent = "agent"
)

func NewRole(role string) bool {
	switch role {
	case Role_Driver,
		Role_Passenger,
		Role_Admin,
		Role_Agent:
		return true
	default:
		return false
	}
}

// Account types say what kind of account somebody has and, for the ones that can have
// sub accounts, what their sub accounts are. A sub account is a user row of its own so
// that everything keyed to a passenger id, joining a Pick & Drop service, a seat on a
// shift, attendance, ratings, keeps working unchanged, but it has no number and no
// password and is only ever reached by its parent signing in and naming it.
//
// Adding another account type that can have sub accounts is one constant here and one
// entry in subAccountPolicies. Nothing else needs to know about it.
const (
	AccountType_Standard = "standard"
	AccountType_Parent   = "parent"
	AccountType_Child    = "child"

	// Sub_Account_Header names the sub account a parent is acting as on one request
	Sub_Account_Header = "X-Sub-Account"

	// SUB_ACCOUNT_DATA_KEY is the key in a push notification's data that carries the
	// sub account it is about, when it reached its parent's phone on its behalf
	SUB_ACCOUNT_DATA_KEY = "subAccountId"
)

// SubAccountPolicy is what an account type that can have sub accounts allows.
type SubAccountPolicy struct {
	// SubAccountType is the type its sub accounts are given
	SubAccountType string
	// Role is the role the sub accounts act in, and the role the owner needs to hold
	Role string
	// Max is how many sub accounts one owner can have
	Max int
}

var subAccountPolicies = map[string]SubAccountPolicy{
	AccountType_Parent: {SubAccountType: AccountType_Child, Role: Role_Passenger, Max: 10},
}

// SubAccountPolicyFor returns the policy of an account type, and false for a type that
// cannot have sub accounts.
func SubAccountPolicyFor(accountType string) (SubAccountPolicy, bool) {
	policy, ok := subAccountPolicies[accountType]

	return policy, ok
}

// SelfSelectableAccountType says whether somebody may switch their own account to this
// type: the standard one and every type that can have sub accounts. A sub account's
// type is never chosen, it is given when the sub account is made.
func SelfSelectableAccountType(accountType string) bool {
	if accountType == AccountType_Standard {
		return true
	}

	_, ok := subAccountPolicies[accountType]

	return ok
}

// Self_Registrable_Roles are the roles somebody may give themselves by registering.
// An admin is never one of them, admins are made by other admins.
func Self_Registrable_Role(role string) bool {
	switch role {
	case Role_Driver,
		Role_Passenger:
		return true
	default:
		return false
	}
}

// pick & drop membership status, shared by driver, vehicle and passenger rows. A row
// is never reused, every request is its own row so the membership history survives
const (
	Membership_Status_Pending   = "pending"
	Membership_Status_Approved  = "approved"
	Membership_Status_Rejected  = "rejected"
	Membership_Status_Withdrawn = "withdrawn"
	Membership_Status_Left      = "left"
	Membership_Status_Removed   = "removed"
	Membership_Status_Closed    = "closed"
	Membership_Status_All       = "all"
)

// join request kinds and the decisions an owner can take on them
const (
	Request_Type_Driver    = "driver"
	Request_Type_Vehicle   = "vehicle"
	Request_Type_Passenger = "passenger"

	Request_Action_Approve = "approve"
	Request_Action_Reject  = "reject"
	Request_Action_Remove  = "remove"

	// how a driver belongs to a service: able to drive its shifts, or only through the
	// vehicles they brought, which other drivers then drive
	Join_Type_Driver   = "driver"
	Join_Type_Vehicles = "vehicles"
)

// what the caller is to a pick & drop service
const (
	Service_Role_Owner     = "owner"
	Service_Role_Driver    = "driver"
	Service_Role_Passenger = "passenger"
	Service_Role_None      = "none"
)

// shift, shift passenger, occurrence and attendance states
const (
	Shift_Status_Active    = "active"
	Shift_Status_Completed = "completed"
	Shift_Status_Deleted   = "deleted"
	Shift_Status_All       = "all"

	// the longest a term shift can be set to run in one go, from today
	Term_Shift_Max_Days = 366
	// the owner of a term shift is warned this many days before it ends
	Shift_Ending_Notice_Days = 7

	Join_Request_Pending   = "pending"
	Join_Request_Approved  = "approved"
	Join_Request_Rejected  = "rejected"
	Join_Request_Withdrawn = "withdrawn"
	Join_Request_Cancelled = "cancelled"

	Shift_Passenger_Active  = "active"
	Shift_Passenger_Removed = "removed"

	Removal_Reason_Owner           = "removed_by_owner"
	Removal_Reason_Left_Service    = "left_service"
	Removal_Reason_Removed_Service = "removed_from_service"
	Removal_Reason_Shift_Deleted   = "shift_deleted"
	Removal_Reason_Account_Deleted = "account_deleted"
	Removal_Reason_Suspended       = "suspended"
	Removal_Reason_Stopped_Riding  = "stopped_riding"

	// a trip is scheduled until its driver starts it, in transit until they mark its
	// last stop, then completed. One nobody started is closed as missed.
	Occurrence_Status_Scheduled  = "scheduled"
	Occurrence_Status_In_Transit = "in_transit"
	Occurrence_Status_Completed  = "completed"
	Occurrence_Status_Missed     = "missed"

	// how far a trip has got at each stop of its route
	Stop_Status_Pending = "pending"
	Stop_Status_Reached = "reached"
	Stop_Status_Skipped = "skipped"

	Attendance_Present = "present"
	Attendance_Absent  = "absent"

	// who last changed a passenger's attendance for a trip
	Attendance_Marked_By_Passenger = "passenger"
	Attendance_Marked_By_Driver    = "driver"

	// what a driver rating was given for
	Rating_Source_Ride  = "ride"
	Rating_Source_Shift = "shift"
)

// fees a passenger pays a service each month, and payments its owner makes to drivers.
// Both are paid outside the app and only recorded in it.
const (
	// one payment toward a month's fee: claimed by the passenger until the owner
	// confirms it, or disputes it when the money never came. The owner's own record of
	// a payment is confirmed from the start.
	Fee_Status_Claimed   = "claimed"
	Fee_Status_Confirmed = "confirmed"
	Fee_Status_Disputed  = "disputed"
	// the passenger took a claim back before the owner answered it. The row is kept,
	// but no list or sum counts it any more.
	Fee_Status_Withdrawn = "withdrawn"

	Fee_Action_Confirm = "confirm"
	Fee_Action_Dispute = "dispute"

	// where one passenger's month stands. Unconfirmed is only a filter: the months
	// with a claim still waiting on the owner, whatever else they are.
	Fee_Month_Paid    = "paid"
	Fee_Month_Partial = "partial"
	Fee_Month_Pending = "pending"
	// no fee is set for the month and nothing was paid toward it, so nothing is owed
	Fee_Month_No_Fee      = "no_fee"
	Fee_Month_Unconfirmed = "unconfirmed"
	Fee_Month_All         = "all"

	// who wrote a fee payment down
	Payment_Recorder_Passenger = "passenger"
	Payment_Recorder_Owner     = "owner"

	// what a driver said about a payment the owner recorded to them
	Payment_Ack_Pending      = "pending"
	Payment_Ack_Received     = "received"
	Payment_Ack_Not_Received = "not_received"
	Payment_Ack_All          = "all"
	// the owner took the payment back before the driver answered it. The row is kept,
	// but no list or sum counts it any more.
	Payment_Ack_Withdrawn = "withdrawn"
)

// What a dashboard asks its reader to look at. Each item is a type the app can route on,
// a count, an amount when money is involved, and a sentence to show as it is. Only the
// ones with something in them are sent.
const (
	// a driver's dashboard
	Attention_No_Vehicle              = "no_vehicle"
	Attention_Bookings_To_Confirm     = "bookings_to_confirm"
	Attention_Trip_To_Start           = "trip_to_start"
	Attention_Payments_To_Acknowledge = "payments_to_acknowledge"

	// a Pick & Drop owner's dashboard
	Attention_Join_Requests         = "join_requests"
	Attention_Trips_Not_Started     = "trips_not_started"
	Attention_Fee_Claims            = "fee_claims"
	Attention_Fees_Outstanding      = "fees_outstanding"
	Attention_Missed_Trips          = "missed_trips"
	Attention_Payments_Not_Received = "payments_not_received"

	Attention_Message_No_Vehicle              = "Register a vehicle to start offering rides"
	Attention_Message_Bookings_To_Confirm     = "%d booking(s) on your rides are waiting for you to reserve the seats"
	Attention_Message_Trip_To_Start           = "Your trip on the shift %s can be started now, it is due at %s"
	Attention_Message_Payments_To_Acknowledge = "%d payment(s) from owners, %s in all, are waiting for you to say whether they reached you"
	Attention_Message_Join_Requests           = "%d join request(s) are waiting for your decision"
	Attention_Message_Trips_Not_Started       = "%d of today's trips should have started by now and have not"
	Attention_Message_Fee_Claims              = "%d passenger(s) say they paid toward %s, confirm or dispute what they sent"
	Attention_Message_Fees_Outstanding        = "%s of the fees for %s is still owed by %d passenger(s)"
	Attention_Message_Missed_Trips            = "%d trip(s) were missed in the last 7 days"
	Attention_Message_Payments_Not_Received   = "%d payment(s) you recorded to drivers were marked not received"

	// What the reader can do about an item, each one a ready request the app sends as
	// it is given. request: send it after the reader confirms. list: GET it and show
	// what comes back, each item acted on with the call its own screen already uses.
	// form: open a form that sends to it, body holds what is already known.
	// every route lives under this, and an action's path starts with it
	Api_Prefix = "/api/v1"

	Action_Kind_Request = "request"
	Action_Kind_List    = "list"
	Action_Kind_Form    = "form"

	Action_Label_Register_Vehicle  = "Register a vehicle"
	Action_Label_Start_Trip        = "Start trip"
	Action_Label_Open_Trip         = "Open trip"
	Action_Label_Announce          = "Tell passengers"
	Action_Label_Reserve_All       = "Reserve all"
	Action_Label_Review_Bookings   = "Review bookings"
	Action_Label_Ride_Bookings     = "See bookings"
	Action_Label_Change_Seats      = "Change seats"
	Action_Label_Cancel_Ride       = "Cancel ride"
	Action_Label_Review_Payments   = "Review payments"
	Action_Label_Late_Trips        = "See today's trips"
	Action_Label_Review_Drivers    = "Review driver requests"
	Action_Label_Review_Vehicles   = "Review vehicle offers"
	Action_Label_Review_Passengers = "Review passenger requests"
	Action_Label_Review_Claims     = "Confirm or dispute"
	Action_Label_Remind_All        = "Remind everyone owing"
	Action_Label_See_Owing         = "See who owes"
	Action_Label_Missed_Trips      = "See missed trips"

	// bookings a driver reserves from the dashboard
	Booking_Not_Found        = "Booking not found"
	Booking_Already_Reserved = "This booking is already reserved"

	// how far back a dashboard's recent figures reach
	Dashboard_Rating_Days = 30
	Dashboard_Trend_Days  = 7
	// how many latest reviews a driver's dashboard shows
	Dashboard_Recent_Reviews = 3
	// how many trips under way an owner's dashboard lists
	Dashboard_On_The_Road = 20
)

// OTP Operations
// NOTE: if u add anything here then also add in VerifyOTPOperations function in utils
const (
	ACTIVATE_VEHICLE_OPERATION = "ACTIVATE_VEHICLE"
	UPDATE_PASSWORD_OPERATION  = "UPDATE_PASSWORD"
	FORGOT_PASSWORD_OPERATION  = "FORGOT_PASSWORD"
	UPDATE_PIN_OPERATION       = "UPDATE_PIN"
	FORGOT_PIN_OPERATION       = "FORGOT_PIN"
	BOOK_RIDE_OPERATION        = "BOOK_RIDE"

	// ACTIVATE_ROLE_OPERATION is a prefix, not an operation: the role being confirmed
	// is stuck on the end of it, so ACTIVATE_ROLE_DRIVER and ACTIVATE_ROLE_PASSENGER.
	// There is one per role rather than one for the account, because confirming a
	// number for driving must not quietly confirm it for riding as well, and because
	// a role added later then needs no new constant here at all.
	ACTIVATE_ROLE_OPERATION = "ACTIVATE_ROLE_"

	// there is one password for a person now, whatever roles they hold, so the
	// password operations are no longer written once per kind of account
	// UPDATE_MOBILE_OPERATION confirms a new mobile number: the code goes to the new
	// number, so only somebody holding it can move the account there
	UPDATE_MOBILE_OPERATION      = "UPDATE_MOBILE"
	ACTIVATE_DRIVER_OPERATION    = ACTIVATE_ROLE_OPERATION + "DRIVER"
	ACTIVATE_PASSENGER_OPERATION = ACTIVATE_ROLE_OPERATION + "PASSENGER"
)

// SMS Keys
const (
	SMS_KEY_MOBILE_NUMBER = "mobileNumber"
	SMS_KEY_MESSAGE       = "message"
)

// Notifications Key
const (
	NOTIFICATION_KEY_RIDE_ID         = "rideId"
	NOTIFICATION_KEY_SHIFT_ID        = "shiftId"
	NOTIFICATION_KEY_SERVICE_ID      = "serviceId"
	NOTIFICATION_KEY_REQUEST_ID      = "requestId"
	NOTIFICATION_KEY_OCCURRENCE_DATE = "occurrenceDate"
	NOTIFICATION_KEY_STOP_SEQUENCE   = "stopSequence"
	NOTIFICATION_KEY_ANNOUNCEMENT_ID = "announcementId"
	NOTIFICATION_KEY_MONTH           = "month"
	NOTIFICATION_KEY_PAYMENT_ID      = "paymentId"
	NOTIFICATION_KEY_STATUS          = "status"
)

// deep linking url types
const (
	LIKE_TYPE_RIDE_URL          = "RIDE_URL"
	LIKE_TYPE_RIDE_REQUEST_URL  = "RIDE_REQUEST_URL"
	LIKE_TYPE_SHIFT_URL         = "SHIFT_URL"
	LIKE_TYPE_SHIFT_REQUEST_URL = "SHIFT_REQUEST_URL"
	LIKE_TYPE_PICKDROP_URL      = "PICKDROP_URL"
	LIKE_TYPE_PICKDROP_AD_URL   = "PICKDROP_AD_URL"
)

// place notifications: a passenger follows places to hear about the rides taking them
// in, a driver follows places to hear about the ride requests that do
const (
	Device_Key = "device_id"

	NOTIFICATION_TITLE_RIDE_PLACE_ALERT         = "New Ride For Your Places"
	NOTIFICATION_TITLE_RIDE_REQUEST_PLACE_ALERT = "New Ride Request For Your Places"

	NOTIFICATION_MESSAGE_RIDE_PLACE_ALERT         = "A ride from %s to %s leaves at %s"
	NOTIFICATION_MESSAGE_RIDE_REQUEST_PLACE_ALERT = "%d seat(s) needed from %s to %s at %s"

	// the data every place alert carries, the app draws the notification and its open
	// button from it
	NOTIFICATION_KEY_TYPE     = "type"
	NOTIFICATION_KEY_TITLE    = "title"
	NOTIFICATION_KEY_BODY     = "body"
	NOTIFICATION_KEY_OPEN_URL = "openUrl"
	NOTIFICATION_KEY_ACTION   = "action"

	// the action of a place alert, also the category an iOS app registers its open button under
	NOTIFICATION_ACTION_OPEN_URL = "OPEN_URL"

	Notification_Places_Max_Count = 10
	DeviceId_Max_Len              = 128
	FCM_Max_Len                   = 512

	DisplayDateTimeLayout = "02 Jan 03:04 PM"
)

// refusals added by the 2026-10-12 end to end pass
const (
	Ride_Already_Booked_By_Number                  = "This number already holds a booking on this ride, unbook it first to change the seats"
	Ride_Not_Yours                                 = "Ride not found"
	Vehicle_Number_Taken                           = "Vehicle number %s is already registered"
	Service_Name_Taken                             = "A Pick & Drop service named %s already exists, choose another name"
	Repeated_Stop                                  = "location %d is the same place as location %d, a route has to go somewhere"
	Shift_Never_Runs                               = "None of the shift's days fall between its start and end date, so it would never run"
	Passenger_Stop_Dropped                         = "%d passenger(s) board at %s, which the new route no longer stops at, move them to another stop first"
	Attendance_Too_Far_Ahead                       = "Attendance can be marked at most %d days ahead"
	Shift_Requests_Limit                           = "You can keep at most %d shift requests open, delete one first"
	NOTIFICATION_MESSAGE_SHIFT_PASSENGER_SUSPENDED = "%s was suspended by SathSawari and has been taken off the shift %s"
	NOTIFICATION_MESSAGE_SHIFT_DRIVER_SUSPENDED    = "%s, who drives the shift %s, was suspended by SathSawari, assign another driver"
	NOTIFICATION_MESSAGE_SHIFT_PASSENGER_STOPPED   = "%s switched riding off and has been taken off the shift %s"
	Rejoin_Cooldown                                = "Your last request to this service was %s, you can ask again from %s"
	Nothing_Waiting_On_OTP                         = "Nothing is waiting on a code for this number, start again"
)

////////////////////////////// ADMIN CONSOLE //////////////////////////////

// The roles an admin can hold inside the console. They are fixed rather than editable:
// each one is a built-in set of permissions, below. An admin holds exactly one, kept on
// their admin profile, and the first admin ever created is a super admin.
const (
	Admin_Role_Super      = "super_admin"
	Admin_Role_Operations = "operations"
	Admin_Role_Support    = "support"
	Admin_Role_Finance    = "finance"
)

// What a console route can ask for. A route names the permission it needs and the
// admin's role either has it or does not.
const (
	Perm_Overview_View       = "overview.view"
	Perm_Users_View          = "users.view"
	Perm_Users_Manage        = "users.manage"
	Perm_Verifications       = "verifications.manage"
	Perm_Rides_View          = "rides.view"
	Perm_Broadcast_View      = "broadcast.view"
	Perm_Broadcast_Send      = "broadcast.send"
	Perm_Complaints_View     = "complaints.view"
	Perm_Complaints_Manage   = "complaints.manage"
	Perm_Settings_View       = "settings.view"
	Perm_Settings_Manage     = "settings.manage"
	Perm_Admins_Manage       = "admins.manage"
	Perm_Audit_View          = "audit.view"
	Perm_Finance_View        = "finance.view"
	Perm_Reports_View        = "reports.view"
	Perm_Pickdrop_View       = "pickdrop.view"
	Perm_Shifts_View         = "shifts.view"
	Perm_Vehicles_View       = "vehicles.view"
	Perm_Agents_View         = "agents.view"
	Perm_Agents_Manage       = "agents.manage"
	Perm_Agents_Pay          = "agents.pay"
	Perm_Agents_Support      = "agents.support"
	Admin_Role_Not_Found     = "Unknown admin"
	Admin_Last_Super         = "You cannot do this to your own account, ask another super admin"
	Admin_Username_Taken     = "That username is already taken"
	Admin_Current_Password   = "The current password is wrong"
	Complaint_Not_Found      = "Complaint not found"
	Complaint_Too_Many_Open  = "You already have %d complaints waiting for an answer, wait for a reply before sending another"
	Setting_Unknown          = "Unknown setting %s"
	Broadcast_Already_Sent   = "This message has already gone out and cannot be changed"
	Announcement_Not_Found   = "Announcement not found"
	Broadcast_Not_Found      = "Broadcast not found"
	Max_Open_Complaints      = 5
	Complaint_Subject_Max    = 120
	Complaint_Message_Max    = 2000
	Audit_Detail_Max_Length  = 1000
	Complaint_Status_Open    = "open"
	Complaint_Status_Working = "in_progress"
	Complaint_Status_Done    = "resolved"
	Complaint_Status_Closed  = "closed"
	Complaint_Status_All     = "all"
	Complaint_Msg_User       = "user"
	Complaint_Msg_Reply      = "reply"
	Complaint_Msg_Note       = "note"
)

var adminRolePermissions = map[string][]string{
	Admin_Role_Super: {
		Perm_Overview_View, Perm_Users_View, Perm_Users_Manage, Perm_Verifications, Perm_Rides_View,
		Perm_Broadcast_View, Perm_Broadcast_Send, Perm_Complaints_View, Perm_Complaints_Manage,
		Perm_Settings_View, Perm_Settings_Manage, Perm_Admins_Manage, Perm_Audit_View,
		Perm_Finance_View, Perm_Reports_View, Perm_Pickdrop_View, Perm_Shifts_View, Perm_Vehicles_View,
		Perm_Agents_View, Perm_Agents_Manage, Perm_Agents_Pay, Perm_Agents_Support,
	},
	Admin_Role_Operations: {
		Perm_Overview_View, Perm_Users_View, Perm_Users_Manage, Perm_Verifications, Perm_Rides_View,
		Perm_Broadcast_View, Perm_Broadcast_Send, Perm_Complaints_View,
		Perm_Reports_View, Perm_Pickdrop_View, Perm_Shifts_View, Perm_Vehicles_View,
		Perm_Agents_View, Perm_Agents_Manage,
	},
	Admin_Role_Support: {
		Perm_Overview_View, Perm_Users_View, Perm_Rides_View,
		Perm_Broadcast_View, Perm_Broadcast_Send, Perm_Complaints_View, Perm_Complaints_Manage,
		Perm_Pickdrop_View, Perm_Shifts_View, Perm_Vehicles_View,
		Perm_Agents_View, Perm_Agents_Support,
	},
	Admin_Role_Finance: {
		Perm_Overview_View, Perm_Users_View, Perm_Rides_View, Perm_Settings_View, Perm_Settings_Manage,
		Perm_Finance_View, Perm_Reports_View, Perm_Pickdrop_View, Perm_Shifts_View, Perm_Vehicles_View,
		Perm_Agents_View, Perm_Agents_Pay,
	},
}

// AdminRoleNames is the fixed roles in the order the console lists them
var AdminRoleNames = []string{Admin_Role_Super, Admin_Role_Operations, Admin_Role_Support, Admin_Role_Finance}

func NewAdminRole(role string) bool {
	_, ok := adminRolePermissions[role]
	return ok
}

// AdminPermissions is what a role may do, in a stable order, for the console to show
// and hide its own menus by.
func AdminPermissions(role string) []string {
	return append([]string{}, adminRolePermissions[role]...)
}

func AdminCan(role, permission string) bool {
	for _, allowed := range adminRolePermissions[role] {
		if allowed == permission {
			return true
		}
	}

	return false
}

func NewComplaintStatus(status string) bool {
	switch status {
	case Complaint_Status_Open, Complaint_Status_Working, Complaint_Status_Done, Complaint_Status_Closed:
		return true
	default:
		return false
	}
}

func NewComplaintCategory(category string) bool {
	switch category {
	case "ride", "payment", "driver", "passenger", "safety", "app", "other":
		return true
	default:
		return false
	}
}

// SettingDef describes one server side setting the console edits. Number settings are
// bounded by Min and Max, and a list setting holds up to Max short strings.
type SettingDef struct {
	Key         string
	Kind        string // number, int, bool, text, list
	Default     any
	Min         float64
	Max         float64
	Label       string
	Description string
}

var Settings = []SettingDef{
	{"farePerKm", "number", 0.0, 0, 10000, "Fare per km", "What a ride costs for each kilometre, stored only for now"},
	{"baseFare", "number", 0.0, 0, 100000, "Base fare", "The fixed part of a fare, stored only for now"},
	{"commissionPercent", "number", 0.0, 0, 100, "Commission %", "The share of a fare the platform keeps, stored only for now"},
	{"serviceAreas", "list", []string{}, 0, 100, "Service areas", "The cities the app serves, one per line"},
	{"otpExpirySeconds", "int", 120, 30, 900, "OTP expiry (seconds)", "How long a one-time code stays valid"},
	{"otpMaxAttempts", "int", 5, 1, 10, "OTP max attempts", "Wrong codes allowed before a code is thrown away"},
	{"minAppVersion", "text", "", 0, 20, "Minimum app version", "Apps older than this are told to update"},
	{"latestAppVersion", "text", "", 0, 20, "Latest app version", "The newest published app version"},
	{"maintenanceMode", "bool", false, 0, 0, "Maintenance mode", "Switch the apps to the maintenance screen"},
	{"maintenanceMessage", "text", "", 0, 300, "Maintenance message", "What the maintenance screen says"},
}

// the folders under the media folder, one for each thing a picture can be of
const (
	Media_Profiles = "profiles"
	Media_Vehicles = "vehicles"
)

////////////////////////////// CHAT //////////////////////////////

const (
	NOTIFICATION_TYPE_CHAT_MESSAGE       = "chat_message"
	NOTIFICATION_TYPE_CHAT_POLL          = "chat_poll"
	NOTIFICATION_TYPE_CHAT_JOIN_REQUEST  = "chat_join_request"
	NOTIFICATION_TYPE_CHAT_JOIN_DECISION = "chat_join_decision"
	NOTIFICATION_TYPE_CHAT_GROUP         = "chat_group"

	NOTIFICATION_KEY_GROUP_ID    = "groupId"
	NOTIFICATION_KEY_MESSAGE_ID  = "messageId"
	NOTIFICATION_KEY_POLL_ID     = "pollId"
	NOTIFICATION_KEY_KIND        = "kind"
	NOTIFICATION_KEY_SENDER_NAME = "senderName"

	NOTIFICATION_TITLE_CHAT_JOIN_REQUEST = "New group join request"
	NOTIFICATION_TITLE_CHAT_APPROVED     = "Group request approved"
	NOTIFICATION_TITLE_CHAT_REJECTED     = "Group request rejected"
	NOTIFICATION_TITLE_CHAT_ADDED        = "Added to a group"
	NOTIFICATION_TITLE_CHAT_REMOVED      = "Removed from a group"

	NOTIFICATION_MESSAGE_CHAT_JOIN_REQUEST = "%s asked to join %s"
	NOTIFICATION_MESSAGE_CHAT_APPROVED     = "You are now in %s"
	NOTIFICATION_MESSAGE_CHAT_REJECTED     = "Your request to join %s was not approved"
	NOTIFICATION_MESSAGE_CHAT_ADDED        = "You were added to %s"
	NOTIFICATION_MESSAGE_CHAT_REMOVED      = "You were removed from %s"
	NOTIFICATION_MESSAGE_CHAT_POLL         = "New poll: %s"

	Chat_Group_Status_Active  = "active"
	Chat_Group_Status_Deleted = "deleted"

	Chat_Member_Pending   = "pending"
	Chat_Member_Approved  = "approved"
	Chat_Member_Rejected  = "rejected"
	Chat_Member_Removed   = "removed"
	Chat_Member_Left      = "left"
	Chat_Member_Withdrawn = "withdrawn"
	// what a caller is to a group when they hold no member row
	Chat_Standing_Owner = "owner"
	Chat_Standing_None  = "none"

	Chat_Message_Text   = "text"
	Chat_Message_Poll   = "poll"
	Chat_Message_System = "system"

	Chat_Poll_Open   = "open"
	Chat_Poll_Closed = "closed"

	// the events sent down the chat socket. Names beginning with "call." are kept for
	// call signalling, which will travel on the same socket.
	Chat_Event_Ready           = "ready"
	Chat_Event_Pong            = "pong"
	Chat_Event_Error           = "error"
	Chat_Event_Message_New     = "chat.message.new"
	Chat_Event_Message_Deleted = "chat.message.deleted"
	Chat_Event_Poll_Updated    = "chat.poll.updated"
	Chat_Event_Group_Updated   = "chat.group.updated"
	Chat_Event_Group_Ended     = "chat.group.ended"
	Chat_Event_Call_Prefix     = "call."

	Chat_Name_Max_Len        = 100
	Chat_Description_Max_Len = 500
	Chat_Message_Max_Len     = 2000
	Chat_Question_Max_Len    = 200
	Chat_Client_Id_Max_Len   = 64
	Chat_Poll_Options_Min    = 2
	Chat_Members_Per_Call    = 200
	Chat_Groups_Per_Service  = 50
	Chat_Ride_Chats_Max      = 100
	Chat_Templates_Per_Group = 30
	Chat_Messages_Page_Size  = 50
	Chat_Messages_Page_Max   = 100
	Chat_Send_Limit          = 30
	Chat_Send_Window_Seconds = 10
	Chat_Socket_Ping_Seconds = 30
	Chat_Socket_Auth_Seconds = 10
	Chat_Socket_Max_Frame    = 16 * 1024
	Chat_Socket_Send_Buffer  = 64
	Chat_Socket_Per_User     = 10
	Chat_Push_Workers        = 8
	Chat_Push_Queue          = 5000

	Chat_Group_Not_Found      = "group not found"
	Chat_Not_Member           = "you are not a member of this group"
	Chat_Owner_Only           = "only the owner of the service can do this"
	Chat_Already_Asked        = "you are already in this group or have asked to join it"
	Chat_Request_Not_Found    = "there is no pending request to act on"
	Chat_Not_Service_Member   = "%s is not an approved member of the service"
	Chat_Message_Not_Found    = "message not found"
	Chat_Sending_Too_Fast     = "you are sending messages too quickly, wait a moment"
	Chat_Poll_Not_Found       = "poll not found"
	Chat_Poll_Is_Closed       = "this poll is closed"
	Chat_Poll_Option_Missing  = "that option is not part of this poll"
	Chat_Poll_Full            = "all %d seats of this vehicle are taken"
	Chat_Only_Passengers_Vote = "only passengers of the group can vote"
	Chat_Poll_Has_Shift       = "a shift has already been built from this poll"
	Chat_Poll_No_Driver       = "choose a driver, the poll has none"
	Chat_Template_Not_Found   = "template not found"
	Chat_Limit_Reached        = "no more than %d %s can be kept"
	Chat_Ride_Group           = "this is the chat of a ride, it cannot be changed this way"
	Chat_Ride_Not_Found       = "ride chat not found, it opens once somebody has booked a seat and closes when the ride is over"

	Chat_Kind_Service = "service"
	Chat_Kind_Ride    = "ride"
	// a passenger who has not booked asking the ride's driver about it, the two of them only
	Chat_Kind_Ride_Inquiry = "ride_inquiry"

	// no more new inquiry chats than this from one passenger in the window
	Chat_Inquiry_Limit        = 10
	Chat_Inquiry_Window_Hours = 24
	Chat_System_Seat_Booked   = "Seat booked"

	// errorCode of the refusals the app switches on
	Chat_Code_Ride_Not_Found  = "RIDE_NOT_FOUND"
	Chat_Code_Ride_Closed     = "RIDE_CLOSED"
	Chat_Code_Own_Ride        = "OWN_RIDE"
	Chat_Code_Already_Booked  = "ALREADY_BOOKED"
	Chat_Code_Blocked         = "BLOCKED"
	Chat_Code_Rate_Limited    = "RATE_LIMITED"
	Chat_Code_Not_Booked      = "NOT_BOOKED"
	Chat_Inquiry_Ride_Missing = "ride not found"
	Chat_Inquiry_Ride_Closed  = "this ride has already started or is over"
	Chat_Inquiry_Own_Ride     = "you are the driver of this ride"
	Chat_Inquiry_Booked       = "you have a seat on this ride, use the ride chat"
	Chat_Inquiry_Blocked      = "the driver does not take messages from you on this ride"
	Chat_Inquiry_Limited      = "you have started too many chats today, try again later"
	Chat_Inquiry_Not_Booked   = "you have not booked a seat on this ride, ask the driver from the ride instead"
	Chat_Inquiry_Driver_Only  = "only the driver of the ride can do this"

	Chat_Archive_Ended     = "ended"
	Chat_Archive_Cancelled = "cancelled"
	Chat_Shift_Not_Linked  = "that shift is not linked to this group"

	Chat_System_Shift_Created = "Shift %s was created from the poll \"%s\""
	Chat_System_Trip_Started  = "%s started the trip of %s. First pickup: %s at %s"
	Chat_System_Stop_Reached  = "%s has reached %s"
	Chat_System_Stop_Next     = "%s has reached %s. Next stop: %s"
	Chat_System_Trip_Done     = "The trip of %s is complete"
)

// Live location of a trip under way. The driver's app sends it, the latest point only
// is kept, in redis, and everybody on the trip is told it over the chat socket. It is
// shared until this long after the trip's end time, or after the time it would have
// taken from a late start, whichever is later, so that a driver who never marks the
// last stop is not followed around for the hours until the trip is closed.
const (
	Trip_Location_Grace_Minutes = 30
	Trip_Location_TTL_Hours     = 12
	Kmh_Per_Knot                = 1.852

	Chat_Event_Trip_Location = "trip.location"
	Chat_Event_Trip_Ended    = "trip.ended"

	Location_Not_Shared = "You have no trip under way to share your location for"
)

////////////////////////////// AGENTS //////////////////////////////

const (
	// a person's referral is pending until the number they registered with is proved
	// by its otp, and only then does it count and pay
	Agent_Referral_Pending    = "pending"
	Agent_Referral_Registered = "registered"

	// what an entry on an agent's earnings can be for
	Agent_Earning_Registration = "registration"
	Agent_Earning_Activity     = "activity"
	Agent_Earning_Manual       = "manual"

	// what a referred person doing something is called when it earns the agent money
	Agent_Activity_Ride    = "ride"
	Agent_Activity_Booking = "booking"

	Agent_Payment_Paid   = "paid"
	Agent_Payment_Voided = "voided"

	Agent_Message_From_Agent = "agent"
	Agent_Message_From_Admin = "admin"

	Agent_Code_Prefix = "AG"
	Agent_Code_Chars  = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	Agent_Code_Length = 8

	Agent_Address_Min_Len = 5
	Agent_Address_Max_Len = 300
	Agent_Message_Max_Len = 1000
	Agent_Note_Max_Len    = 200
	// the most one bonus, one rate or one payment can be, in rupees
	Agent_Amount_Max = 10_000_000
	// a bonus window longer than this is not a window
	Agent_Period_Max_Days = 3650

	NOTIFICATION_TYPE_AGENT_REFERRAL = "agent_referral"
	NOTIFICATION_TYPE_AGENT_PAYMENT  = "agent_payment"
	NOTIFICATION_TYPE_AGENT_SUPPORT  = "agent_support_reply"

	NOTIFICATION_TITLE_AGENT_REFERRAL = "New sign up through you"
	NOTIFICATION_TITLE_AGENT_PAYMENT  = "Payment received"
	NOTIFICATION_TITLE_AGENT_SUPPORT  = "Support replied"
	NOTIFICATION_TITLE_AGENT_BONUS    = "Bonus added"

	NOTIFICATION_MESSAGE_AGENT_REFERRAL       = "%s signed up as a %s with your code %s"
	NOTIFICATION_MESSAGE_AGENT_REFERRAL_BONUS = "%s signed up as a %s with your code %s. Rs %d was added to your earnings"
	NOTIFICATION_MESSAGE_AGENT_PAYMENT        = "Rs %d was paid to you. Rs %d is still due"
	NOTIFICATION_MESSAGE_AGENT_SUPPORT        = "Support replied to your message"
	NOTIFICATION_MESSAGE_AGENT_BONUS          = "A bonus of Rs %d was added to your earnings"

	Agent_Code_Invalid           = "This referral code is not valid"
	Agent_Not_Found              = "Agent not found"
	Agent_Already_Exists         = "This mobile number already belongs to an agent"
	Agent_Overpayment            = "That is more than the agent is owed. Rs %d is due"
	Agent_Payment_Already_Voided = "This payment was already cancelled"

	IDCard_Not_Available = "ID cards are not available for your account"
	IDCard_Both_Sides    = "Both sides of the ID card are required"
)

// IDCard_Roles are the roles that can keep an ID card on the platform. The card
// itself belongs to the person, whatever they do here, so opening it to drivers or
// passengers is adding their role to this list and nothing else.
var IDCard_Roles = []string{Role_Agent}

func IDCardAvailable(roles []string) bool {
	for _, held := range roles {
		for _, allowed := range IDCard_Roles {
			if held == allowed {
				return true
			}
		}
	}

	return false
}

// the two sides of an ID card
const (
	IDCard_Front = "front"
	IDCard_Back  = "back"
	Media_IDCard = "idcards"
)

// Agent_Bonus_Roles are the roles of a person an agent brings in, which are the roles
// a bonus can be set for
var Agent_Bonus_Roles = []string{Role_Driver, Role_Passenger}

func NewAgentBonusRole(role string) bool {
	return role == Role_Driver || role == Role_Passenger
}
