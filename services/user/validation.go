package user

import (
	"errors"
	"fmt"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/utils"
	"strings"
	"unicode/utf8"
)

// ValidateRegistration checks a registration whatever role it is for, because the
// person being described is the same person either way. The role itself comes from
// the path and is checked here too: only the roles somebody may give themselves are
// allowed, so nobody registers as an admin.
func ValidateRegistration(request *RegistrationRequest) error {
	if !constants.Self_Registrable_Role(request.Role) {
		return fmt.Errorf(constants.Role_Not_Self_Registrable, request.Role)
	}

	request.Name = utils.CleanName(request.Name)
	request.ReferralCode = database.NormalizeAgentCode(request.ReferralCode)
	if len(request.ReferralCode) > 20 {
		return errors.New(constants.Agent_Code_Invalid)
	}

	var errMessage string
	if utils.IsStringEmptyWithKey(request.Name, "Name", &errMessage) ||
		utils.IsStringEmptyWithKey(request.MobileNumber, "Mobile number", &errMessage) ||
		utils.IsStringEmptyWithKey(request.Password, "Password", &errMessage) {
		return fmt.Errorf(constants.Missing_Data, errMessage)
	}

	if !request.Gender.IsValid() {
		return fmt.Errorf(constants.Invalid_Data, "gender")
	}

	nameLen := utf8.RuneCountInString(request.Name)
	if !(nameLen >= constants.Name_Min_Len && nameLen <= constants.Name_Max_Len) {
		return fmt.Errorf("length of the name should be between %v and %v characters", constants.Name_Min_Len, constants.Name_Max_Len)
	}

	if err := utils.RefuseMarkup("Name", request.Name); err != nil {
		return err
	}

	if err := utils.IsValidMobileNumber(request.MobileNumber); err != nil {
		return err
	}

	// codes are texted through Pakistani SMS providers, so only Pakistani numbers can
	// open an account; numbers already registered keep signing in as before
	if !strings.HasPrefix(request.MobileNumber, constants.Registration_Dial_Code) {
		return errors.New(constants.Not_Pakistani_Number)
	}

	if !utils.IsValidPassword(request.Password) {
		return fmt.Errorf(constants.Invalid_Data, "password")
	}

	return nil
}

func ValidateLogin(request *LoginRequest) error {
	var errMessage string
	if utils.IsStringEmptyWithKey(request.MobileNumber, "Mobile number", &errMessage) ||
		utils.IsStringEmptyWithKey(request.Password, "Password", &errMessage) {
		return fmt.Errorf(constants.Missing_Data, errMessage)
	}

	// naming a role is optional, but a name that is not a role is a mistake worth
	// catching rather than quietly ignoring
	if request.Role != "" && !constants.NewRole(request.Role) {
		return fmt.Errorf(constants.Invalid_Data, "role")
	}

	return utils.IsValidMobileNumber(request.MobileNumber)
}

func ValidateRole(role string) error {
	if !constants.NewRole(role) {
		return fmt.Errorf(constants.Invalid_Data, "role")
	}

	return nil
}

func ValidateSelfRegistrableRole(role string) error {
	if err := ValidateRole(role); err != nil {
		return err
	}

	if !constants.Self_Registrable_Role(role) {
		return fmt.Errorf(constants.Role_Not_Self_Registrable, role)
	}

	return nil
}

func ValidateRoleStatus(request *RoleStatusRequest) error {
	if err := ValidateSelfRegistrableRole(request.Role); err != nil {
		return err
	}

	if request.Status != constants.Status_Active && request.Status != constants.Status_InActive {
		return fmt.Errorf(constants.Invalid_Data, "status")
	}

	return nil
}

func ValidateChangePassword(request *ChangePasswordRequest) error {
	var errMessage string
	if utils.IsStringEmptyWithKey(request.OldPassword, "Old password", &errMessage) ||
		utils.IsStringEmptyWithKey(request.NewPassword, "New password", &errMessage) {
		return fmt.Errorf(constants.Missing_Data, errMessage)
	}

	if !utils.IsValidPassword(request.NewPassword) {
		return fmt.Errorf(constants.Invalid_Data, "password")
	}

	return nil
}

func ValidateUserId(userId string) error {
	if !utils.PKValidation(userId) {
		return fmt.Errorf(constants.Invalid_Data, "user id")
	}

	return nil
}

func ValidateComplaint(request *CreateComplaintRequest) error {
	request.Subject = utils.CleanName(request.Subject)
	request.Message = strings.TrimSpace(request.Message)

	var errMessage string
	if utils.IsStringEmptyWithKey(request.Subject, "Subject", &errMessage) ||
		utils.IsStringEmptyWithKey(request.Message, "Message", &errMessage) {
		return fmt.Errorf(constants.Missing_Data, errMessage)
	}

	if !constants.NewComplaintCategory(request.Category) {
		return fmt.Errorf(constants.Invalid_Data, "category")
	}

	if utf8.RuneCountInString(request.Subject) > constants.Complaint_Subject_Max ||
		utf8.RuneCountInString(request.Message) > constants.Complaint_Message_Max {
		return fmt.Errorf("the subject can be %d characters and the message %d", constants.Complaint_Subject_Max, constants.Complaint_Message_Max)
	}

	if request.RideId != "" {
		if err := utils.ValidateId(request.RideId); err != nil {
			return err
		}
	}

	if err := utils.RefuseMarkup("Subject", request.Subject); err != nil {
		return err
	}

	return utils.RefuseMarkup("Message", request.Message)
}

func ValidateComplaintFollowUp(complaintId string, request *ComplaintFollowUpRequest) error {
	if err := utils.ValidateId(complaintId); err != nil {
		return err
	}

	request.Body = strings.TrimSpace(request.Body)
	if request.Body == "" {
		return fmt.Errorf(constants.Missing_Data, "Message")
	}

	if utf8.RuneCountInString(request.Body) > constants.Complaint_Message_Max {
		return fmt.Errorf("the message can be %d characters", constants.Complaint_Message_Max)
	}

	return utils.RefuseMarkup("Message", request.Body)
}

////////////////////////////// PROFILE EDITS //////////////////////////////

func ValidateProfileUpdate(request *UpdateProfileRequest) error {
	if request.Name == nil && request.Gender == nil {
		return fmt.Errorf(constants.Missing_Data, "Something to change")
	}

	if request.Name != nil {
		name := utils.CleanName(*request.Name)
		request.Name = &name

		if utils.IsStringEmpty(name) {
			return fmt.Errorf(constants.Missing_Data, "Name")
		}

		nameLen := utf8.RuneCountInString(name)
		if !(nameLen >= constants.Name_Min_Len && nameLen <= constants.Name_Max_Len) {
			return fmt.Errorf("length of the name should be between %v and %v characters", constants.Name_Min_Len, constants.Name_Max_Len)
		}

		if err := utils.RefuseMarkup("Name", name); err != nil {
			return err
		}
	}

	if request.Gender != nil && !request.Gender.IsValid() {
		return fmt.Errorf(constants.Invalid_Data, "gender")
	}

	return nil
}

func ValidateChangeMobile(request *ChangeMobileRequest) error {
	request.NewMobileNumber = utils.HandleMobileNumberInQuery(request.NewMobileNumber)

	var errMessage string
	if utils.IsStringEmptyWithKey(request.NewMobileNumber, "New mobile number", &errMessage) ||
		utils.IsStringEmptyWithKey(request.Password, "Password", &errMessage) {
		return fmt.Errorf(constants.Missing_Data, errMessage)
	}

	if err := utils.IsValidMobileNumber(request.NewMobileNumber); err != nil {
		return err
	}

	if !strings.HasPrefix(request.NewMobileNumber, constants.Registration_Dial_Code) {
		return errors.New(constants.Not_Pakistani_Number)
	}

	return nil
}
