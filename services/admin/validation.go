package admin

import (
	"errors"
	"fmt"
	"math"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/utils"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func ValidateAdminLogin(request *AdminLoginRequest) error {
	var errMessage string
	if utils.IsStringEmptyWithKey(request.Username, "Username", &errMessage) ||
		utils.IsStringEmptyWithKey(request.Password, "Password", &errMessage) {
		return fmt.Errorf(constants.Missing_Data, errMessage)
	}

	usernameLen := len(request.Username)
	passwordLen := len(request.Password)

	if !(usernameLen >= constants.Username_Min_Len && usernameLen <= constants.Username_Max_Len) {
		return fmt.Errorf("length of the username should be between %v and %v characters", constants.MobileNumber_Min_Len, constants.MobileNumber_Max_Len)
	}
	if !(passwordLen >= constants.Long_Password_Min_Len && passwordLen <= constants.Long_Password_Max_Len) {
		return fmt.Errorf("length of the password should be between %v and %v characters", constants.Long_Password_Min_Len, constants.Long_Password_Max_Len)
	}

	return nil
}

func ValidatePage(page int) error {
	if page != 0 {
		if page < constants.Page_Min_Value || page > constants.Page_Max_Value {
			return fmt.Errorf("value of the page number should be between %v and %v", constants.Page_Min_Value, constants.Page_Max_Value)
		}
	}

	return nil
}

func ParseApprochFilter(ctx *gin.Context) (filter ApprochFilter, err error) {
	filter = ApprochFilter{
		Type:    ctx.Query(constants.Type_Key),
		Handled: ctx.Query("handled"),
		Search:  searchOf(ctx),
	}

	if filter.Type != "" && !constants.NewApprochType(filter.Type) {
		return filter, fmt.Errorf(constants.Invalid_Data, "type")
	}
	if !oneOf(filter.Handled, "true", "false") {
		return filter, fmt.Errorf(constants.Invalid_Data, "handled")
	}

	return
}

func ValidateHandleApproch(approchId string, request *HandleApprochRequest) error {
	if err := utils.ValidateId(approchId); err != nil {
		return fmt.Errorf(constants.Invalid_Data, "message id")
	}

	request.Note = strings.TrimSpace(request.Note)
	if len(request.Note) > 300 {
		return fmt.Errorf("the note should not be longer than %d characters", 300)
	}

	return utils.RefuseMarkup("note", request.Note)
}

func ValidateBoardcastRequest(request *AdminBroadcastRequest) error {
	var errMessage string
	if utils.IsStringEmptyWithKey(request.Title, "Title", &errMessage) ||
		utils.IsStringEmptyWithKey(request.Message, "Message", &errMessage) {
		return fmt.Errorf(constants.Missing_Data, errMessage)
	}

	if !constants.NewNotificationType(request.NotificationType) {
		return fmt.Errorf(constants.Invalid_Data, "notification type")
	}

	switch {
	case len(request.UserIds) > 0:
		if len(request.UserIds) > 1000 {
			return errors.New("a message can name up to 1000 accounts")
		}
		seen := map[string]bool{}
		unique := make([]string, 0, len(request.UserIds))
		for _, id := range request.UserIds {
			if err := utils.ValidateId(id); err != nil {
				return fmt.Errorf(constants.Invalid_Data, "user id")
			}
			if !seen[id] {
				seen[id] = true
				unique = append(unique, id)
			}
		}
		request.UserIds = unique
		request.UserType = constants.Broadcast_Audience_Users
	case request.UserType == constants.Broadcast_Audience_All:
	case strings.HasPrefix(request.UserType, constants.Broadcast_Audience_Service_Prefix):
		if err := utils.ValidateId(strings.TrimPrefix(request.UserType, constants.Broadcast_Audience_Service_Prefix)); err != nil {
			return fmt.Errorf(constants.Invalid_Data, "service id")
		}
	case request.UserType == constants.Role_Driver || request.UserType == constants.Role_Passenger:
	default:
		return fmt.Errorf(constants.Invalid_Data, "user type")
	}

	return validateSchedule(request.ScheduleAt)
}

func ValidateAnnouncementRequest(request *AnnouncementRequest) error {
	var errMessage string
	if utils.IsStringEmptyWithKey(request.Title, "Title", &errMessage) ||
		utils.IsStringEmptyWithKey(request.Message, "Message", &errMessage) ||
		utils.IsStringEmptyWithKey(request.Message, "Type", &errMessage) {
		return fmt.Errorf(constants.Missing_Data, errMessage)
	}

	if !constants.NewAnnouncementType(request.Type) {
		return fmt.Errorf(constants.Invalid_Data, "notification type")
	}

	return validateSchedule(request.ScheduleAt)
}

// ValidateAccountStatus checks a moderation status change. Only the two states an
// admin can put an account into are accepted, pending belongs to the otp flow and
// is never something an admin sets by hand.
func ValidateAccountStatus(id string, request *AdminStatusRequest) error {
	if err := utils.ValidateId(id); err != nil {
		return err
	}

	if request.Status != constants.Status_Active && request.Status != constants.Status_InActive {
		return fmt.Errorf(constants.Invalid_Data, "status")
	}

	return nil
}

func ValidateSearchFilters(status string) error {
	if !utils.IsStringEmpty(status) &&
		status != constants.Status_Active &&
		status != constants.Status_InActive &&
		status != constants.Status_PendingApproval {
		return fmt.Errorf(constants.Invalid_Data, "status")
	}

	return nil
}

// ParseAdminShiftFilter reads the same search shape the owner's own shift and shift
// request lists use, so an admin filtering the whole platform gets the identical
// day-of-week, place and time-window rules.
func ParseAdminShiftFilter(status, dayOfWeek, search, startTime, endTime string) (filter adminShiftFilter, err error) {
	if !utils.IsStringEmpty(startTime) {
		if filter.StartTime, err = utils.NormalizeClock(startTime); err != nil {
			return filter, fmt.Errorf(constants.Invalid_Data, "start time, use HH:MM")
		}
	}

	if !utils.IsStringEmpty(endTime) {
		if filter.EndTime, err = utils.NormalizeClock(endTime); err != nil {
			return filter, fmt.Errorf(constants.Invalid_Data, "end time, use HH:MM")
		}
	}

	switch status {
	case "":
		filter.Status = constants.Shift_Status_All
	case constants.Shift_Status_Active, constants.Shift_Status_Completed, constants.Shift_Status_All:
		filter.Status = status
	default:
		return filter, fmt.Errorf(constants.Invalid_Data, "status, use active, completed or all")
	}

	if !utils.IsStringEmpty(dayOfWeek) {
		filter.DayOfWeek = utils.ToInt(dayOfWeek)
		if filter.DayOfWeek < constants.Day_Of_Week_Min_Value || filter.DayOfWeek > constants.Day_Of_Week_Max_Value {
			return filter, fmt.Errorf(constants.Invalid_Data, "day of week, use 1 for Monday to 7 for Sunday")
		}
	}

	filter.Search = strings.TrimSpace(search)
	if len(filter.Search) > constants.General_Max_Len {
		return filter, fmt.Errorf("length of the search should not be more than %v characters", constants.General_Max_Len)
	}

	return filter, nil
}

// ValidateVerificationFilters checks the filters of the verification list and fills
// in the defaults: the requests still waiting, for drivers.
func ValidateVerificationFilters(status, kind string) (string, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if status == "" {
		status = constants.Verification_Status_Pending
	}

	switch status {
	case constants.Verification_Status_Pending,
		constants.Verification_Status_Approved,
		constants.Verification_Status_Rejected,
		constants.Verification_Status_Withdrawn,
		constants.Verification_Status_Revoked,
		constants.Verification_Status_All:
	default:
		return "", fmt.Errorf(constants.Invalid_Data, "status")
	}

	if kind != "" {
		if _, known := constants.VerificationKinds[kind]; !known {
			return "", fmt.Errorf(constants.Invalid_Data, "kind")
		}
	}

	return status, nil
}

func ValidateVerificationDecision(requestId string, request *VerificationDecisionRequest) error {
	if err := utils.ValidateId(requestId); err != nil {
		return err
	}

	request.Action = strings.ToLower(strings.TrimSpace(request.Action))
	request.Note = strings.TrimSpace(request.Note)

	switch request.Action {
	case constants.Verification_Action_Approve:
	case constants.Verification_Action_Reject, constants.Verification_Action_Revoke:
		// the driver is told why, so it cannot be left blank
		if request.Note == "" {
			return errors.New(constants.Verification_Note_Required)
		}
	default:
		return fmt.Errorf(constants.Invalid_Data, "action")
	}

	if len(request.Note) > constants.Verification_Note_Max_Len {
		return fmt.Errorf("length of the note should be at most %v characters", constants.Verification_Note_Max_Len)
	}

	return utils.RefuseMarkup("note", request.Note)
}

////////////////////////////// ADMIN ACCOUNTS, AUDIT, COMPLAINTS, SETTINGS //////////////////////////////

func validateAdminPassword(password string) error {
	if !utils.IsValidPassword(password) {
		return fmt.Errorf(constants.Invalid_Data, "password, it needs upper and lower case letters, a digit and a special character")
	}

	return nil
}

func validateAdminName(name *string) error {
	*name = utils.CleanName(*name)

	var errMessage string
	if utils.IsStringEmptyWithKey(*name, "Name", &errMessage) {
		return fmt.Errorf(constants.Missing_Data, errMessage)
	}

	if len([]rune(*name)) < constants.Name_Min_Len || len([]rune(*name)) > constants.Name_Max_Len {
		return fmt.Errorf("length of the name should be between %v and %v characters", constants.Name_Min_Len, constants.Name_Max_Len)
	}

	return utils.RefuseMarkup("Name", *name)
}

func ValidateCreateAdmin(request *CreateAdminRequest) error {
	request.Username = strings.TrimSpace(request.Username)

	if err := validateAdminName(&request.Name); err != nil {
		return err
	}

	if len(request.Username) < constants.Username_Min_Len || len(request.Username) > constants.Username_Max_Len ||
		strings.ContainsAny(request.Username, " <>") {
		return fmt.Errorf("length of the username should be between %v and %v characters, without spaces", constants.Username_Min_Len, constants.Username_Max_Len)
	}

	if !constants.NewAdminRole(request.Role) {
		return fmt.Errorf(constants.Invalid_Data, "role")
	}

	if request.Mobile = strings.TrimSpace(request.Mobile); request.Mobile != "" {
		if err := utils.IsValidMobileNumber(request.Mobile); err != nil {
			return err
		}
	}

	return validateAdminPassword(request.Password)
}

func ValidateUpdateAdmin(adminId string, request *UpdateAdminRequest) error {
	if err := utils.ValidateId(adminId); err != nil {
		return err
	}

	if request.Name == nil && request.Role == nil && request.Status == nil && request.Mobile == nil {
		return fmt.Errorf(constants.Missing_Data, "Something to change")
	}

	if request.Mobile != nil {
		mobile := strings.TrimSpace(*request.Mobile)
		if mobile != "" {
			if err := utils.IsValidMobileNumber(mobile); err != nil {
				return err
			}
		}
		request.Mobile = &mobile
	}

	if request.Name != nil {
		if err := validateAdminName(request.Name); err != nil {
			return err
		}
	}

	if request.Role != nil && !constants.NewAdminRole(*request.Role) {
		return fmt.Errorf(constants.Invalid_Data, "role")
	}

	if request.Status != nil && *request.Status != constants.Status_Active && *request.Status != constants.Status_InActive {
		return fmt.Errorf(constants.Invalid_Data, "status")
	}

	return nil
}

// parseDateFilter reads YYYY-MM-DD, and for an end date means the whole of that day
func parseDateFilter(value string, endOfDay bool) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}

	day, err := time.Parse("2006-01-02", value)
	if err != nil {
		return nil, fmt.Errorf(constants.Invalid_Data, "date, use YYYY-MM-DD")
	}

	if endOfDay {
		day = day.AddDate(0, 0, 1)
	}

	return &day, nil
}

func ParseAuditFilter(ctx *gin.Context) (filter AuditFilter, err error) {
	filter = AuditFilter{
		AdminId:    ctx.Query(constants.Admin_Key),
		Action:     ctx.Query("action"),
		TargetType: ctx.Query("target_type"),
		TargetId:   ctx.Query("target_id"),
	}

	if filter.From, err = parseDateFilter(ctx.Query("from"), false); err != nil {
		return
	}

	filter.To, err = parseDateFilter(ctx.Query("to"), true)

	return
}

func ParseComplaintFilter(ctx *gin.Context) (filter ComplaintFilter, err error) {
	filter = ComplaintFilter{
		Status:   ctx.DefaultQuery(constants.Status_Key, constants.Complaint_Status_All),
		Category: ctx.Query("category"),
		Assigned: ctx.Query("assigned"),
		Search:   ctx.Query(constants.Search_Loc_Key),
	}

	if filter.Status != constants.Complaint_Status_All && !constants.NewComplaintStatus(filter.Status) {
		err = fmt.Errorf(constants.Invalid_Data, "status")
	}

	if filter.Category != "" && !constants.NewComplaintCategory(filter.Category) {
		err = fmt.Errorf(constants.Invalid_Data, "category")
	}

	return
}

func ValidateUpdateComplaint(complaintId string, request *UpdateComplaintRequest) error {
	if err := utils.ValidateId(complaintId); err != nil {
		return err
	}

	if request.Status == nil && request.AssignedTo == nil {
		return fmt.Errorf(constants.Missing_Data, "Something to change")
	}

	if request.Status != nil && !constants.NewComplaintStatus(*request.Status) {
		return fmt.Errorf(constants.Invalid_Data, "status")
	}

	return nil
}

func ValidateComplaintBody(complaintId string, request *ComplaintBodyRequest) error {
	if err := utils.ValidateId(complaintId); err != nil {
		return err
	}

	request.Body = strings.TrimSpace(request.Body)
	if request.Body == "" {
		return fmt.Errorf(constants.Missing_Data, "Message")
	}

	if len([]rune(request.Body)) > constants.Complaint_Message_Max {
		return fmt.Errorf("length of the message should be at most %v characters", constants.Complaint_Message_Max)
	}

	return utils.RefuseMarkup("Message", request.Body)
}

// ValidateSettings checks every sent setting against its definition and returns the
// values the way they are stored: numbers as float64, lists as []string.
func ValidateSettings(request UpdateSettingsRequest) (clean map[string]any, err error) {
	if len(request.Settings) == 0 {
		return nil, fmt.Errorf(constants.Missing_Data, "Settings")
	}

	clean = map[string]any{}
	for key, value := range request.Settings {
		var def *constants.SettingDef
		for i := range constants.Settings {
			if constants.Settings[i].Key == key {
				def = &constants.Settings[i]
			}
		}
		if def == nil {
			return nil, fmt.Errorf(constants.Setting_Unknown, key)
		}

		invalid := fmt.Errorf(constants.Invalid_Data, key)

		switch def.Kind {
		case "number", "int":
			number, ok := value.(float64)
			if !ok || number < def.Min || number > def.Max || (def.Kind == "int" && number != math.Trunc(number)) {
				return nil, invalid
			}
			clean[key] = number
		case "bool":
			flag, ok := value.(bool)
			if !ok {
				return nil, invalid
			}
			clean[key] = flag
		case "text":
			text, ok := value.(string)
			text = strings.TrimSpace(text)
			if !ok || float64(len([]rune(text))) > def.Max {
				return nil, invalid
			}
			if err = utils.RefuseMarkup(key, text); err != nil {
				return nil, err
			}
			clean[key] = text
		case "list":
			items, ok := value.([]any)
			if !ok || float64(len(items)) > def.Max {
				return nil, invalid
			}
			list := []string{}
			for _, item := range items {
				text, ok := item.(string)
				text = utils.CleanName(text)
				if !ok || text == "" || len([]rune(text)) > 60 {
					return nil, invalid
				}
				if err = utils.RefuseMarkup(key, text); err != nil {
					return nil, err
				}
				list = append(list, text)
			}
			clean[key] = list
		}
	}

	return clean, nil
}

// validateSchedule needs a moment still to come, and not too far off
func validateSchedule(at *time.Time) error {
	if at == nil {
		return nil
	}

	if !at.After(time.Now()) || at.After(time.Now().AddDate(0, 0, 90)) {
		return fmt.Errorf(constants.Invalid_Data, "schedule time, it must be in the future and within 90 days")
	}

	return nil
}

func ValidateUpdateAnnouncement(announcementId string, request *UpdateAnnouncementRequest) error {
	if err := utils.ValidateId(announcementId); err != nil {
		return err
	}

	if request.Title == nil && request.Message == nil && request.Link == nil && request.Type == nil && request.ScheduleAt == nil {
		return fmt.Errorf(constants.Missing_Data, "Something to change")
	}

	if request.Type != nil && !constants.NewAnnouncementType(*request.Type) {
		return fmt.Errorf(constants.Invalid_Data, "announcement type")
	}

	for name, field := range map[string]*string{"Title": request.Title, "Message": request.Message} {
		if field == nil {
			continue
		}
		*field = strings.TrimSpace(*field)
		if *field == "" {
			return fmt.Errorf(constants.Missing_Data, name)
		}
	}

	return validateSchedule(request.ScheduleAt)
}

////////////////////////////// FILTERS AND EDITS THE CONSOLE SENDS //////////////////////////////

// oneOf says whether value is empty or one of the allowed words
func oneOf(value string, allowed ...string) bool {
	if value == "" {
		return true
	}

	for _, word := range allowed {
		if value == word {
			return true
		}
	}

	return false
}

func parseDay(name, value string) (string, error) {
	if value == "" {
		return "", nil
	}

	if _, err := time.Parse("2006-01-02", value); err != nil {
		return "", fmt.Errorf("%s should be a date like 2026-01-31", name)
	}

	return value, nil
}

func optionalId(name, value string) error {
	if value == "" {
		return nil
	}

	if err := utils.ValidateId(value); err != nil {
		return fmt.Errorf(constants.Invalid_Data, name)
	}

	return nil
}

func ParseDriverFilter(ctx *gin.Context) (filter DriverFilter, err error) {
	filter = DriverFilter{
		Search:   searchOf(ctx),
		Status:   ctx.Query(constants.Status_Key),
		Verified: ctx.Query("verified"),
	}

	if !oneOf(filter.Status, constants.Status_Active, constants.Status_InActive) {
		err = fmt.Errorf(constants.Invalid_Data, "status")
	} else if !oneOf(filter.Verified, "true", "false") {
		err = fmt.Errorf(constants.Invalid_Data, "verified")
	}

	return
}

func ParseVehicleFilter(ctx *gin.Context) (filter VehicleFilter, err error) {
	filter = VehicleFilter{
		Search:   searchOf(ctx),
		Status:   ctx.Query(constants.Status_Key),
		DriverId: ctx.Query(constants.Driver_Key),
	}

	if !oneOf(filter.Status, constants.Status_Active, constants.Status_InActive, constants.Vehicle_Status_Blocked, constants.Vehicle_Status_Restricted) {
		return filter, fmt.Errorf(constants.Invalid_Data, "status")
	}

	err = optionalId("driver id", filter.DriverId)

	return
}

func ParseRideFilter(ctx *gin.Context) (filter RideFilter, err error) {
	filter = RideFilter{
		Search:   searchOf(ctx),
		DriverId: ctx.Query(constants.Driver_Key),
		Status:   ctx.Query(constants.Status_Key),
	}

	if filter.From, err = parseDay("from", ctx.Query("from")); err != nil {
		return
	}
	if filter.To, err = parseDay("to", ctx.Query("to")); err != nil {
		return
	}
	if filter.From != "" && filter.To != "" && filter.From > filter.To {
		return filter, errors.New("from should not be after to")
	}
	if !oneOf(filter.Status, rideStatusActive, rideStatusCompleted, rideStatusCancelled) {
		return filter, fmt.Errorf(constants.Invalid_Data, "status")
	}

	err = optionalId("driver id", filter.DriverId)

	return
}

func ValidateUpdateDriver(driverId string, request *UpdateDriverRequest) error {
	if err := utils.ValidateId(driverId); err != nil {
		return fmt.Errorf(constants.Invalid_Data, "driver id")
	}

	if request.DriverName == nil && request.DriverMobile == nil && request.VehicleNumber == nil && request.VehicleInfo == nil {
		return fmt.Errorf(constants.Missing_Data, "Something to change")
	}

	if request.DriverName != nil {
		name := utils.CleanName(*request.DriverName)
		if len(name) < constants.Name_Min_Len || len(name) > constants.Name_Max_Len {
			return fmt.Errorf("length of the name should be between %v and %v characters", constants.Name_Min_Len, constants.Name_Max_Len)
		}
		if err := utils.RefuseMarkup("name", name); err != nil {
			return err
		}
		request.DriverName = &name
	}

	if request.DriverMobile != nil {
		mobile := strings.TrimSpace(*request.DriverMobile)
		if err := utils.IsValidMobileNumber(mobile); err != nil {
			return err
		}
		request.DriverMobile = &mobile
	}

	if request.VehicleId != nil {
		if err := utils.ValidateId(*request.VehicleId); err != nil {
			return fmt.Errorf(constants.Invalid_Data, "vehicle id")
		}
	}

	if request.VehicleNumber != nil {
		number := utils.NormalizeVehicleNumber(*request.VehicleNumber)
		if len(number) < constants.VehicleNumber_Min_Len || len(number) > constants.VehicleNumber_Max_Len {
			return fmt.Errorf("length of the vehicle number should be between %v and %v characters", constants.VehicleNumber_Min_Len, constants.VehicleNumber_Max_Len)
		}
		request.VehicleNumber = &number
	}

	if request.VehicleInfo != nil {
		info := strings.TrimSpace(*request.VehicleInfo)
		if len(info) < constants.VehicleInfo_Min_Len || len(info) > constants.VehicleInfo_Max_Len {
			return fmt.Errorf("length of the vehicle information should be between %v and %v characters", constants.VehicleInfo_Min_Len, constants.VehicleInfo_Max_Len)
		}
		if err := utils.RefuseMarkup("vehicle information", info); err != nil {
			return err
		}
		request.VehicleInfo = &info
	}

	return nil
}

func ValidateVehicleStatus(vehicleId string, request *UpdateVehicleStatusRequest) error {
	if err := utils.ValidateId(vehicleId); err != nil {
		return fmt.Errorf(constants.Invalid_Data, "vehicle id")
	}

	if request.Status == "" || !oneOf(request.Status, constants.Status_Active, constants.Vehicle_Status_Blocked, constants.Vehicle_Status_Restricted) {
		return fmt.Errorf(constants.Invalid_Data, "status")
	}

	request.Note = strings.TrimSpace(request.Note)
	if len(request.Note) > 300 {
		return fmt.Errorf("the note should not be longer than %d characters", 300)
	}

	return utils.RefuseMarkup("note", request.Note)
}

func ValidateCancelRide(rideId string, request *CancelRideRequest) error {
	if err := utils.ValidateId(rideId); err != nil {
		return fmt.Errorf(constants.Invalid_Data, "ride id")
	}

	request.Reason = strings.TrimSpace(request.Reason)
	if len(request.Reason) < 3 || len(request.Reason) > 300 {
		return errors.New("say why the ride is cancelled, between 3 and 300 characters")
	}

	return utils.RefuseMarkup("reason", request.Reason)
}

func ParseFinanceFilter(ctx *gin.Context) (filter FinanceFilter, err error) {
	filter = FinanceFilter{ServiceId: ctx.Query(constants.Service_Key), DriverId: ctx.Query(constants.Driver_Key)}

	if err = optionalId("service id", filter.ServiceId); err != nil {
		return
	}
	if err = optionalId("driver id", filter.DriverId); err != nil {
		return
	}
	if filter.From, err = parseDay("from", ctx.Query("from")); err != nil {
		return
	}
	if filter.To, err = parseDay("to", ctx.Query("to")); err != nil {
		return
	}
	if filter.From != "" && filter.To != "" && filter.From > filter.To {
		err = errors.New("from should not be after to")
	}

	return
}

// ParseReportFilter reads the range and grouping of a report: the last 30 days by day
// unless asked, and never more than a year at once
func ParseReportFilter(ctx *gin.Context) (filter ReportFilter, err error) {
	filter = ReportFilter{GroupBy: ctx.DefaultQuery("group_by", "day"), CSV: ctx.Query("format") == "csv"}

	if !oneOf(filter.GroupBy, "day", "week", "month") {
		return filter, fmt.Errorf(constants.Invalid_Data, "group_by")
	}
	if format := ctx.Query("format"); format != "" && format != "csv" && format != "json" {
		return filter, fmt.Errorf(constants.Invalid_Data, "format")
	}

	today := time.Now().In(constants.Business_Location)
	if filter.To, err = parseDay("to", ctx.Query("to")); err != nil {
		return
	}
	if filter.To == "" {
		filter.To = today.Format("2006-01-02")
	}
	if filter.From, err = parseDay("from", ctx.Query("from")); err != nil {
		return
	}
	if filter.From == "" {
		to, _ := time.Parse("2006-01-02", filter.To)
		filter.From = to.AddDate(0, 0, -29).Format("2006-01-02")
	}

	from, _ := time.Parse("2006-01-02", filter.From)
	to, _ := time.Parse("2006-01-02", filter.To)
	if from.After(to) {
		return filter, errors.New("from should not be after to")
	}
	if to.Sub(from) > 366*24*time.Hour {
		return filter, errors.New("a report covers one year at most")
	}

	return
}

func ParseReviewFilter(ctx *gin.Context) (filter ReviewFilter, err error) {
	filter = ReviewFilter{DriverId: ctx.Query(constants.Driver_Key), Hidden: ctx.Query("hidden"), Search: searchOf(ctx)}

	if !oneOf(filter.Hidden, "true", "false") {
		return filter, fmt.Errorf(constants.Invalid_Data, "hidden")
	}

	err = optionalId("driver id", filter.DriverId)

	return
}

////////////////////////////// AGENTS //////////////////////////////

func ValidateCreateAgent(request *CreateAgentRequest) error {
	if err := validateAdminName(&request.Name); err != nil {
		return err
	}

	request.Mobile = strings.TrimSpace(request.Mobile)
	if utils.IsStringEmpty(request.Mobile) {
		return fmt.Errorf(constants.Missing_Data, "Mobile number")
	}

	if err := utils.IsValidMobileNumber(request.Mobile); err != nil {
		return err
	}

	// the same numbers that can sign up, agents are reached through the same codes
	if !strings.HasPrefix(request.Mobile, constants.Registration_Dial_Code) {
		return errors.New(constants.Not_Pakistani_Number)
	}

	if err := validateAgentAddress(&request.Address); err != nil {
		return err
	}

	if request.Gender = strings.ToLower(strings.TrimSpace(request.Gender)); request.Gender != "" {
		if gender := utils.Gender(request.Gender); !gender.IsValid() {
			return fmt.Errorf(constants.Invalid_Data, "gender")
		}
	}

	if request.Password != "" {
		return validateAdminPassword(request.Password)
	}

	return nil
}

func validateAgentAddress(address *string) error {
	*address = strings.TrimSpace(*address)

	if *address == "" {
		return fmt.Errorf(constants.Missing_Data, "Address")
	}

	if length := len([]rune(*address)); length < constants.Agent_Address_Min_Len || length > constants.Agent_Address_Max_Len {
		return fmt.Errorf("length of the address should be between %v and %v characters", constants.Agent_Address_Min_Len, constants.Agent_Address_Max_Len)
	}

	return utils.RefuseMarkup("Address", *address)
}

func ValidateUpdateAgent(agentId string, request *UpdateAgentRequest) error {
	if err := utils.ValidateId(agentId); err != nil {
		return err
	}

	if request.Name == nil && request.Address == nil {
		return errors.New(constants.General_Error)
	}

	if request.Name != nil {
		if err := validateAdminName(request.Name); err != nil {
			return err
		}
	}

	if request.Address != nil {
		return validateAgentAddress(request.Address)
	}

	return nil
}

func ValidateAgentStatus(agentId string, request *AgentStatusRequest) error {
	if err := utils.ValidateId(agentId); err != nil {
		return err
	}

	if request.Status != constants.Status_Active && request.Status != constants.Status_InActive {
		return fmt.Errorf(constants.Invalid_Data, "status")
	}

	return nil
}

func validateAgentAmount(amount int64, field string) error {
	if amount < 1 || amount > constants.Agent_Amount_Max {
		return fmt.Errorf("the %s should be between Rs 1 and %s", field, utils.Rupees(constants.Agent_Amount_Max))
	}

	return nil
}

func validateAgentNote(note *string) error {
	*note = strings.TrimSpace(*note)

	if len([]rune(*note)) > constants.Agent_Note_Max_Len {
		return fmt.Errorf("the note can be at most %d characters", constants.Agent_Note_Max_Len)
	}

	return utils.RefuseMarkup("Note", *note)
}

func ValidateSetAgentRate(request *SetAgentRateRequest) error {
	if request.AgentId != "" {
		if err := utils.ValidateId(request.AgentId); err != nil {
			return err
		}
	}

	if !constants.NewAgentBonusRole(request.Role) {
		return fmt.Errorf(constants.Invalid_Data, "role")
	}

	for field, amount := range map[string]int64{"registration bonus": request.RegistrationBonus, "activity bonus": request.ActivityBonus} {
		if amount < 0 || amount > constants.Agent_Amount_Max {
			return fmt.Errorf("the %s should be between Rs 0 and %s", field, utils.Rupees(constants.Agent_Amount_Max))
		}
	}

	if request.PeriodDays < 0 || request.PeriodDays > constants.Agent_Period_Max_Days {
		return fmt.Errorf("the period should be between 0 and %d days", constants.Agent_Period_Max_Days)
	}

	if request.ActivityCap < 0 || request.ActivityCap > 100000 {
		return fmt.Errorf(constants.Invalid_Data, "activity cap")
	}

	// a bonus with no window would pay for ever, so one has to be chosen on purpose
	if request.ActivityBonus > 0 && request.PeriodDays < 1 {
		return errors.New("an activity bonus needs a period of at least one day")
	}

	return nil
}

func ValidateAgentRateTarget(agentId, role string) error {
	if err := utils.ValidateId(agentId); err != nil {
		return err
	}

	if !constants.NewAgentBonusRole(role) {
		return fmt.Errorf(constants.Invalid_Data, "role")
	}

	return nil
}

// ValidateAgentPayment checks the payment and works out the day it was made, in the
// platform's own timezone when none is given
func ValidateAgentPayment(request *AgentPaymentRequest) (paidOn time.Time, err error) {
	if err = utils.ValidateId(request.AgentId); err != nil {
		return
	}

	if err = validateAgentAmount(request.Amount, "payment"); err != nil {
		return
	}

	if err = validateAgentNote(&request.Note); err != nil {
		return
	}

	now := time.Now()
	if request.PaidOn == "" {
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC), nil
	}

	paidOn, err = time.Parse("2006-01-02", request.PaidOn)
	if err != nil {
		return paidOn, fmt.Errorf(constants.Invalid_Data, "paidOn, use YYYY-MM-DD")
	}

	if paidOn.After(now.Add(24 * time.Hour)) {
		return paidOn, errors.New("a payment cannot be dated in the future")
	}

	return
}

func ValidateAgentBonus(request *AgentBonusRequest) error {
	if err := utils.ValidateId(request.AgentId); err != nil {
		return err
	}

	if err := validateAgentAmount(request.Amount, "bonus"); err != nil {
		return err
	}

	if err := validateAgentNote(&request.Note); err != nil {
		return err
	}

	if request.Note == "" {
		return fmt.Errorf(constants.Missing_Data, "Note")
	}

	return nil
}

func ValidateAgentSupportReply(request *AgentSupportReplyRequest) error {
	if err := utils.ValidateId(request.AgentId); err != nil {
		return err
	}

	request.Message = strings.TrimSpace(request.Message)
	if request.Message == "" {
		return fmt.Errorf(constants.Missing_Data, "Message")
	}

	if len([]rune(request.Message)) > constants.Agent_Message_Max_Len {
		return fmt.Errorf("the message can be at most %d characters", constants.Agent_Message_Max_Len)
	}

	return utils.RefuseMarkup("Message", request.Message)
}

func ValidateAgentSupportRead(request *AgentSupportReadRequest) error {
	if err := utils.ValidateId(request.AgentId); err != nil {
		return err
	}

	if request.Read == nil {
		return fmt.Errorf(constants.Missing_Data, "read")
	}

	return nil
}

func ValidateAgentIDCardSide(side string) error {
	if side != constants.IDCard_Front && side != constants.IDCard_Back {
		return fmt.Errorf(constants.Invalid_Data, "side")
	}

	return nil
}
