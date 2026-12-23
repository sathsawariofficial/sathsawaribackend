package utils

import (
	"fmt"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"
	"strconv"
	"time"
)

type APIResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
	// set on a few refusals the app has to tell apart, empty and left out otherwise
	ErrorCode string `json:"errorCode,omitempty"`
}

type Gender string

func (g *Gender) IsValid() bool {
	switch g.String() {
	case constants.Gender_Male, constants.Gender_Female:
		return true
	default:
		return false
	}
}

func (g Gender) String() string {
	return string(g)
}

func ToString(val interface{}) string {
	return fmt.Sprintf("%v", val)
}

func ToInt(val string) int {
	var iVal int

	if !IsStringEmpty(val) {
		iVal64, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			logger.LogError(constants.DEFAULT_SESSION, fmt.Sprintf("Failed to convert value %v to int: %v", val, err.Error()))
		}

		iVal = int(iVal64)
	}

	return iVal
}

func ToUInt32(val string) uint32 {
	var iVal uint32

	if !IsStringEmpty(val) {
		iVal64, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			logger.LogError(constants.DEFAULT_SESSION, fmt.Sprintf("Failed to convert value %v to uint32: %v", val, err.Error()))
		}

		iVal = uint32(iVal64)
	}

	return iVal
}

func ToInt32(val string) int32 {
	var iVal int32

	if !IsStringEmpty(val) {
		iVal64, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			logger.LogError(constants.DEFAULT_SESSION, fmt.Sprintf("Failed to convert value %v to int32: %v", val, err.Error()))
		}
		iVal = int32(iVal64)
	}

	return iVal
}

func ToInt64(val string) int64 {
	var iVal int64
	var err error

	if !IsStringEmpty(val) {
		iVal, err = strconv.ParseInt(val, 10, 64)
		if err != nil {
			logger.LogError(constants.DEFAULT_SESSION, fmt.Sprintf("Failed to convert value %v to int64: %v", val, err.Error()))
		}
	}

	return iVal
}

func ToFloat64(val string) float64 {
	var iVal float64
	var err error

	if !IsStringEmpty(val) {
		iVal, err = strconv.ParseFloat(val, 64)
		if err != nil {
			logger.LogError(constants.DEFAULT_SESSION, fmt.Sprintf("Failed to convert value %v to float64: %v", val, err.Error()))
		}
	}

	return iVal
}

func MustFloat64(val string) (float64, error) {
	var iVal float64
	var err error

	if !IsStringEmpty(val) {
		iVal, err = strconv.ParseFloat(val, 64)
		if err != nil {
			logger.LogError(constants.DEFAULT_SESSION, fmt.Sprintf("Failed to convert value %v to float64: %v", val, err.Error()))
		}
	}

	return iVal, err
}

type Location struct {
	ID       int     `json:"id"`
	Name     string  `json:"name"`
	District string  `json:"district"`
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	Category string  `json:"category"`
}

// Refusal is a business rule turning a request down. It is declared in constants,
// which pkgs/database can reach and this package cannot be reached from, and aliased
// here so that every caller that already says utils.Refusal goes on working.
type Refusal = constants.Refusal

// RouteLocation is one place of an ordered route with the time it is reached. Every
// api that takes a route shares it: advertisements, shift requests, shifts and a
// passenger's weekly availability.
type RouteLocation struct {
	Location string  `json:"location"`
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	Time     string  `json:"time"`
}

type SMSResponse struct {
	Response SMSResponseDetails `json:"response"`
}

type SMSResponseDetails struct {
	Errorno     string `json:"errorno"`
	Status      string `json:"status"`
	Description string `json:"description"`
}

type AnnouncementType string

// ChatMessageView is a chat message as the api returns it and the socket sends it,
// the same shape either way.
type ChatMessageView struct {
	Id              string            `json:"id"`
	Seq             int64             `json:"seq"`
	GroupId         string            `json:"groupId"`
	SenderId        string            `json:"senderId"`
	SenderName      string            `json:"senderName"`
	Kind            string            `json:"kind"`
	Text            string            `json:"text"`
	PollId          string            `json:"pollId,omitempty"`
	Data            map[string]string `json:"data,omitempty"`
	ClientMessageId string            `json:"clientMessageId,omitempty"`
	Deleted         bool              `json:"deleted"`
	CreatedAt       time.Time         `json:"createdAt"`
}

// ChatFrame is what travels down a chat socket.
type ChatFrame struct {
	Type string `json:"type"`
	Data any    `json:"data,omitempty"`
}

// ChatPush is one push notification about a chat.
type ChatPush struct {
	UserId string
	Title  string
	Body   string
	Data   map[string]string
}
