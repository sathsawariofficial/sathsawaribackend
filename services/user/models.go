package user

import (
	"rideshare/pkgs/utils"
	"time"
)

// RegistrationRequest is what somebody sends to join the platform in a role. It is
// the same shape whichever role they are asking for, because a person is a person:
// the role comes from the path, not from the body.
//
// A number that is already here is not an error. Somebody who drives and now wants
// to ride sends this with the password of the account they already have, and gets
// the second role on the same account rather than a second account.
type RegistrationRequest struct {
	DeviceId     string       `json:"deviceId"`
	MobileNumber string       `json:"mobile"`
	Name         string       `json:"name"`
	Gender       utils.Gender `json:"gender"`
	Password     string       `json:"password"`
	EXTPassword  string       `json:"-"`
	// ReferralCode is the code of the agent who brought them, when one did. It only
	// counts for a person new to the platform: somebody who already has an account
	// was not brought by anybody.
	ReferralCode string `json:"referralCode"`
	// Role is filled in from the path, never from what the caller sent
	Role string `json:"-"`
}

type RegistrationResponse struct {
	UserId string   `json:"userId"`
	Roles  []string `json:"roles"`
	OTP    string   `json:"tempOTP"`
	// AddedToExisting says the number was already known and this call gave the
	// account a new role rather than creating one, so the app can say so
	AddedToExisting bool `json:"addedToExisting"`
}

// LoginRequest signs one person in, whatever they do here. Role is optional: leaving
// it out returns a token good for every role they hold, which is what an app showing
// both sides wants, and naming one narrows the token to it, which is what a single
// purpose app should do so a stolen token cannot be used on the other side.
type LoginRequest struct {
	DeviceId     string `json:"deviceId"`
	MobileNumber string `json:"mobile"`
	Password     string `json:"password"`
	FCM          string `json:"fcm"`
	Role         string `json:"role"`
}

type LoginResponse struct {
	Token string   `json:"sessionId"`
	OTP   string   `json:"tempOTP"`
	User  UserInfo `json:"user"`
}

// UserInfo is one person as every api returns them. The parts that belong to a role
// hang off Roles, so a reader never has to guess whether a rating means anything for
// this person, and a role added later shows up here without changing the shape.
type UserInfo struct {
	ID         string `json:"id"`
	Mobile     string `json:"mobile"`
	Name       string `json:"name"`
	Gender     string `json:"gender"`
	Status     string `json:"status"`
	IsVerified bool   `json:"isVerified"`
	// AccountType is standard, or parent for an account that can have sub accounts
	AccountType string `json:"accountType"`
	// ProfilePicture is the address of their picture, empty when they have none
	ProfilePicture string     `json:"profilePicture"`
	Roles          []RoleInfo `json:"roles"`
	// Driver is present only while the person holds the driver role
	Driver *DriverInfo `json:"driver,omitempty"`
}

type RoleInfo struct {
	Role   string `json:"role"`
	Status string `json:"status"`
}

// DriverInfo is the driving side of a person: what used to be half of the driver
// login response and now sits under the one account it belongs to.
type DriverInfo struct {
	Rating       string `json:"rating"`
	HasPin       bool   `json:"hasPin"`
	Verified     bool   `json:"verified"`
	TotalRides   int64  `json:"totalRides"`
	TotalVehicle int64  `json:"totalVehicles"`
}

type ProfileResponse struct {
	User UserInfo `json:"user"`
}

// AddRoleRequest gives an account a role it does not have yet, from the inside: the
// caller is already signed in, so unlike registration nothing has to be proved again.
type AddRoleRequest struct {
	Role string `json:"role"`
}

type RolesResponse struct {
	Roles []RoleInfo `json:"roles"`
	// a fresh session after the roles changed, sent the way login sends it. The one
	// the app is holding lists the roles as they were when it was issued.
	Token string `json:"sessionId,omitempty"`
}

// RoleStatusRequest switches one of your own roles on or off without giving it up.
// Somebody who drives and rides can stop driving for a while and keep riding.
type RoleStatusRequest struct {
	Role   string `json:"role"`
	Status string `json:"status"`
	// Pin is asked for only when the role being switched is driver, which is what
	// guards a driver's account everywhere else
	Pin string `json:"pin"`
}

type ChangePasswordRequest struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

type OTPResponse struct {
	OTP string `json:"tempOTP"`
}

// DeleteRoleRequest gives up one role. The account survives it unless it was the
// last role the person held, in which case the account goes with it.
type DeleteRoleRequest struct {
	Role string `json:"role"`
	Pin  string `json:"pin"`
}

////////////////////////////// COMPLAINTS //////////////////////////////

type CreateComplaintRequest struct {
	Category string `json:"category"`
	Subject  string `json:"subject"`
	Message  string `json:"message"`
	RideId   string `json:"rideId"`
}

type ComplaintFollowUpRequest struct {
	Body string `json:"body"`
}

type ComplaintItem struct {
	ID         string     `json:"id"`
	Category   string     `json:"category"`
	Subject    string     `json:"subject"`
	Message    string     `json:"message"`
	RideId     string     `json:"rideId"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
	ResolvedAt *time.Time `json:"resolvedAt"`
}

// ComplaintThreadEntry is what the user sees of the conversation: their own messages
// and the replies, never the admins' internal notes
type ComplaintThreadEntry struct {
	ID        string    `json:"id"`
	FromAdmin bool      `json:"fromAdmin"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

type ComplaintsResponse struct {
	TotalPages int             `json:"totalPages"`
	Complaints []ComplaintItem `json:"complaints"`
}

type ComplaintDetailResponse struct {
	Complaint ComplaintItem          `json:"complaint"`
	Thread    []ComplaintThreadEntry `json:"thread"`
}

////////////////////////////// PROFILE EDITS //////////////////////////////

// UpdateProfileRequest changes only what is sent. The mobile number is not here: it
// changes through ChangeMobileRequest, because it has to be proved.
type UpdateProfileRequest struct {
	Name   *string       `json:"name"`
	Gender *utils.Gender `json:"gender"`
}

// ChangeMobileRequest asks to move the account to a new number. The password says it
// is really them, and the code sent to the new number says the number is really theirs.
type ChangeMobileRequest struct {
	NewMobileNumber string `json:"newMobileNumber"`
	Password        string `json:"password"`
}

type PictureResponse struct {
	ProfilePicture string `json:"profilePicture"`
}

// IDCardResponse says whether a person may keep an ID card and whether they do. The
// pictures themselves are never sent back, only the console can open them.
type IDCardResponse struct {
	Available bool       `json:"available"`
	HasCard   bool       `json:"hasCard"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
}
