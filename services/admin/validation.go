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

func ValidateApprochInfoReq(approchType, page string) error {
	if utils.IsStringEmpty(approchType) && !constants.NewApprochType(approchType) {
		return fmt.Errorf(constants.Invalid_Data, "approch type")
	}

	return ValidatePage(utils.ToInt(page))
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

	if !constants.NewRole(request.UserType) {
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

	return validateAdminPassword(request.Password)
}

func ValidateUpdateAdmin(adminId string, request *UpdateAdminRequest) error {
	if err := utils.ValidateId(adminId); err != nil {
		return err
	}

	if request.Name == nil && request.Role == nil && request.Status == nil {
		return fmt.Errorf(constants.Missing_Data, "Something to change")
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
