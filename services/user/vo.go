package user

import (
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/utils"
)

// mapUserInfo turns the account and its roles into the one shape every api returns a
// person in. A role's own details hang off the role rather than being flattened onto
// the person, so nothing has to be read as "the rating, which only means something
// if they happen to drive".
func mapUserInfo(user postgress.User, roles []postgress.UserRole) UserInfo {
	mobile := ""
	if user.Mobile != nil {
		mobile = *user.Mobile
	}

	info := UserInfo{
		ID:          user.ID,
		Mobile:      mobile,
		Name:        user.Name,
		Gender:      user.Gender,
		Status:      user.Status,
		IsVerified:  user.Status == constants.Status_Active,
		AccountType: user.AccountType,
	}

	for _, role := range roles {
		info.Roles = append(info.Roles, RoleInfo{Role: role.Role, Status: role.Status})
	}

	return info
}

func registrationResponse(msg string, response RegistrationResponse) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: msg,
		Data:    response,
	}
}

func loginResponse(msg string, response LoginResponse) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: msg,
		Data:    response,
	}
}

func profileResponse(msg string, info UserInfo) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: msg,
		Data:    ProfileResponse{User: info},
	}
}

func rolesResponse(msg string, roles []postgress.UserRole, token string) utils.APIResponse {
	response := RolesResponse{Token: token}
	for _, role := range roles {
		response.Roles = append(response.Roles, RoleInfo{Role: role.Role, Status: role.Status})
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: msg,
		Data:    response,
	}
}

func otpResponse(msg, otp string) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: msg,
		Data:    OTPResponse{OTP: utils.ExposeOTP(otp)},
	}
}

func messageResponse(msg string) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: msg,
	}
}
