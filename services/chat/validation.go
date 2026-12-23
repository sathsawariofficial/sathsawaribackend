package chat

import (
	"errors"
	"fmt"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/utils"
	"strings"
	"time"
	"unicode/utf8"
)

func ValidateId(value, label string) error {
	if utils.IsStringEmpty(value) {
		return fmt.Errorf(constants.Missing_Data, label)
	}

	if utils.ValidateId(value) != nil {
		return fmt.Errorf(constants.Invalid_Data, label)
	}

	return nil
}

func validateText(value *string, label string, maxLen int, required bool) error {
	*value = utils.CleanName(*value)

	if utils.IsStringEmpty(*value) {
		if required {
			return fmt.Errorf(constants.Missing_Data, label)
		}
		return nil
	}

	if utf8.RuneCountInString(*value) > maxLen {
		return fmt.Errorf("length of %s should not be more than %v characters", strings.ToLower(label), maxLen)
	}

	return utils.RefuseMarkup(label, *value)
}

func validateIds(ids []string, label string) error {
	if len(ids) > constants.Chat_Members_Per_Call {
		return fmt.Errorf("no more than %v %s can be sent in one call", constants.Chat_Members_Per_Call, label)
	}

	seen := map[string]bool{}
	for _, id := range ids {
		if err := ValidateId(id, "user id"); err != nil {
			return err
		}
		if seen[id] {
			return fmt.Errorf(constants.Invalid_Data, label+", one is listed twice")
		}
		seen[id] = true
	}

	return nil
}

func ValidateCreateGroup(request *CreateGroupRequest) error {
	if err := validateText(&request.Name, "Name", constants.Chat_Name_Max_Len, true); err != nil {
		return err
	}

	if err := validateText(&request.Description, "Description", constants.Chat_Description_Max_Len, false); err != nil {
		return err
	}

	return validateIds(request.MemberIds, "members")
}

func ValidateUpdateGroup(request *UpdateGroupRequest) error {
	if err := ValidateId(request.GroupId, "group id"); err != nil {
		return err
	}

	if request.Name == nil && request.Description == nil {
		return fmt.Errorf(constants.Missing_Data, "At least one change")
	}

	if request.Name != nil {
		if err := validateText(request.Name, "Name", constants.Chat_Name_Max_Len, true); err != nil {
			return err
		}
	}

	if request.Description != nil {
		return validateText(request.Description, "Description", constants.Chat_Description_Max_Len, false)
	}

	return nil
}

func ValidateGroupId(request *GroupIdRequest) error {
	return ValidateId(request.GroupId, "group id")
}

func ValidateAddMembers(request *AddMembersRequest) error {
	if err := ValidateId(request.GroupId, "group id"); err != nil {
		return err
	}

	if len(request.UserIds) == 0 {
		return fmt.Errorf(constants.Missing_Data, "User ids")
	}

	return validateIds(request.UserIds, "members")
}

func ValidateDecideRequests(request *DecideRequestsRequest) error {
	if err := ValidateId(request.GroupId, "group id"); err != nil {
		return err
	}

	if len(request.Decisions) == 0 || len(request.Decisions) > constants.Chat_Members_Per_Call {
		return fmt.Errorf(constants.Invalid_Data, "decisions")
	}

	for _, decision := range request.Decisions {
		if err := ValidateId(decision.RequestId, "request id"); err != nil {
			return err
		}
	}

	return nil
}

func ValidateGroupShift(request *GroupShiftRequest) error {
	if err := ValidateId(request.GroupId, "group id"); err != nil {
		return err
	}

	return ValidateId(request.ShiftId, "shift id")
}

// ValidateSendMessage keeps the text as it was typed, line breaks and all. It is shown
// as plain text, so nothing in it is refused.
func ValidateSendMessage(request *SendMessageRequest) error {
	if err := ValidateId(request.GroupId, "group id"); err != nil {
		return err
	}

	request.Text = strings.TrimSpace(strings.ReplaceAll(request.Text, "\x00", ""))
	if utils.IsStringEmpty(request.Text) {
		return fmt.Errorf(constants.Missing_Data, "Text")
	}

	if utf8.RuneCountInString(request.Text) > constants.Chat_Message_Max_Len {
		return fmt.Errorf("length of a message should not be more than %v characters", constants.Chat_Message_Max_Len)
	}

	if len(request.ClientMessageId) > constants.Chat_Client_Id_Max_Len {
		return fmt.Errorf(constants.Invalid_Data, "client message id")
	}

	return nil
}

func ValidateRead(request *ReadRequest) error {
	if request.Seq < 0 {
		return fmt.Errorf(constants.Invalid_Data, "seq")
	}

	return ValidateId(request.GroupId, "group id")
}

// validateOptions cleans the stops of a poll. Each needs a time of its own, because a
// shift built from the poll visits them in the order of their times.
func validateOptions(options []PollOptionInput) error {
	if len(options) < constants.Chat_Poll_Options_Min || len(options) > constants.Shift_Locations_Max_Len {
		return fmt.Errorf("a poll needs between %d and %d options", constants.Chat_Poll_Options_Min, constants.Shift_Locations_Max_Len)
	}

	times := map[string]bool{}
	for index := range options {
		option := &options[index]
		label := fmt.Sprintf("Option %d", index+1)

		if err := validateText(&option.Text, label, constants.Location_Max_Len, true); err != nil {
			return err
		}

		clock, err := utils.NormalizeClock(option.Time)
		if err != nil {
			return fmt.Errorf(constants.Invalid_Data, fmt.Sprintf("time of option %d, use HH:MM", index+1))
		}
		if times[clock] {
			return errors.New("two options cannot have the same time")
		}
		times[clock] = true
		option.Time = clock

		if option.Lat < -90 || option.Lat > 90 || option.Lng < -180 || option.Lng > 180 {
			return fmt.Errorf(constants.Invalid_Data, fmt.Sprintf("coordinates of option %d", index+1))
		}
	}

	return nil
}

// ValidateCreatePoll checks what was sent. What a template is still to fill in is
// checked by the service once it has.
func ValidateCreatePoll(request *CreatePollRequest) error {
	if err := ValidateId(request.GroupId, "group id"); err != nil {
		return err
	}

	if !utils.IsStringEmpty(request.TemplateId) {
		if err := ValidateId(request.TemplateId, "template id"); err != nil {
			return err
		}
	}

	if err := validateText(&request.SaveAsTemplate, "Template name", constants.Chat_Name_Max_Len, false); err != nil {
		return err
	}

	if !utils.IsStringEmpty(request.ClosesAt) {
		closes, err := time.ParseInLocation(constants.Minute_Datetime_Layout, request.ClosesAt, constants.Business_Location)
		if err != nil {
			return fmt.Errorf(constants.Invalid_Data, "closesAt, use YYYY-MM-DD HH:MM")
		}
		if !closes.After(database.BusinessNow()) {
			return errors.New("closesAt has to be in the future")
		}
		request.closesAt = &closes
	}

	return nil
}

// validatePollContent is the whole of a poll, after any template has filled it in.
func validatePollContent(question *string, vehicleId, driverId string, options []PollOptionInput) error {
	if err := validateText(question, "Question", constants.Chat_Question_Max_Len, true); err != nil {
		return err
	}

	if err := ValidateId(vehicleId, "vehicle id"); err != nil {
		return err
	}

	if !utils.IsStringEmpty(driverId) {
		if err := ValidateId(driverId, "driver id"); err != nil {
			return err
		}
	}

	return validateOptions(options)
}

func ValidateVote(request *VoteRequest) error {
	if err := ValidateId(request.PollId, "poll id"); err != nil {
		return err
	}

	return ValidateId(request.OptionId, "option id")
}

func ValidatePollId(request *PollIdRequest) error {
	return ValidateId(request.PollId, "poll id")
}

func ValidateSaveTemplate(request *SaveTemplateRequest) error {
	if err := ValidateId(request.GroupId, "group id"); err != nil {
		return err
	}

	if err := validateText(&request.Name, "Name", constants.Chat_Name_Max_Len, true); err != nil {
		return err
	}

	if !utils.IsStringEmpty(request.PollId) {
		return ValidateId(request.PollId, "poll id")
	}

	if utils.IsStringEmpty(request.VehicleId) {
		// a template may leave the vehicle to be chosen when it is posted
		if err := validateText(&request.Question, "Question", constants.Chat_Question_Max_Len, true); err != nil {
			return err
		}
		return validateOptions(request.Options)
	}

	return validatePollContent(&request.Question, request.VehicleId, request.DriverId, request.Options)
}

func ValidateStartInquiry(request *StartInquiryRequest) error {
	return ValidateId(request.RideId, "ride id")
}

func ValidateBlockInquiry(request *BlockInquiryRequest) error {
	return ValidateId(request.GroupId, "group id")
}
