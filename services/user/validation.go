package user

import (
	"errors"
	"fmt"
	"rideshare/pkgs/constants"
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
