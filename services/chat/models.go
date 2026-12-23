package chat

import (
	"rideshare/pkgs/utils"
	"time"
)

type CreateGroupRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	MemberIds   []string `json:"memberIds"`
}

type UpdateGroupRequest struct {
	GroupId     string  `json:"groupId"`
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

type GroupIdRequest struct {
	GroupId string `json:"groupId"`
}

type AddMembersRequest struct {
	GroupId string   `json:"groupId"`
	UserIds []string `json:"userIds"`
}

type MemberDecision struct {
	RequestId string `json:"requestId"`
	Approve   bool   `json:"approve"`
}

type DecideRequestsRequest struct {
	GroupId   string           `json:"groupId"`
	Decisions []MemberDecision `json:"decisions"`
}

type GroupShiftRequest struct {
	GroupId string `json:"groupId"`
	ShiftId string `json:"shiftId"`
}

type SendMessageRequest struct {
	GroupId         string `json:"groupId"`
	Text            string `json:"text"`
	ClientMessageId string `json:"clientMessageId"`
}

// StartInquiryRequest opens the chat of a passenger who has not booked with a ride's driver.
type StartInquiryRequest struct {
	RideId string `json:"rideId"`
}

type BlockInquiryRequest struct {
	GroupId string `json:"groupId"`
}

type ReadRequest struct {
	GroupId string `json:"groupId"`
	Seq     int64  `json:"seq"`
}

// PollOptionInput is one stop and time passengers can pick. The coordinates are
// optional, they travel with the stop into a shift built from the poll.
type PollOptionInput struct {
	Text string  `json:"text"`
	Time string  `json:"time"`
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
}

// CreatePollRequest posts a poll in a group. With a templateId the template fills in
// whatever is left empty here. saveAsTemplate keeps what was posted under that name.
type CreatePollRequest struct {
	GroupId    string            `json:"groupId"`
	TemplateId string            `json:"templateId"`
	Question   string            `json:"question"`
	VehicleId  string            `json:"vehicleId"`
	DriverId   string            `json:"driverId"`
	Options    []PollOptionInput `json:"options"`
	// YYYY-MM-DD HH:MM in Pakistan time, empty leaves it open until the owner closes it
	ClosesAt       string `json:"closesAt"`
	SaveAsTemplate string `json:"saveAsTemplate"`

	closesAt *time.Time
}

type VoteRequest struct {
	PollId   string `json:"pollId"`
	OptionId string `json:"optionId"`
}

type PollIdRequest struct {
	PollId string `json:"pollId"`
}

// SaveTemplateRequest keeps a template in a group, either copied from a poll of that
// group or spelled out.
type SaveTemplateRequest struct {
	GroupId   string            `json:"groupId"`
	Name      string            `json:"name"`
	PollId    string            `json:"pollId"`
	Question  string            `json:"question"`
	VehicleId string            `json:"vehicleId"`
	DriverId  string            `json:"driverId"`
	Options   []PollOptionInput `json:"options"`
}

type GroupSummary struct {
	Id          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	ServiceId   string `json:"serviceId"`
	ServiceName string `json:"serviceName"`
	OwnerId     string `json:"ownerId"`
	// service for the groups of a Pick & Drop service, ride for the chat of one carpool
	// ride, which has no service and whose owner is the ride's driver
	Kind   string `json:"kind"`
	RideId string `json:"rideId,omitempty"`
	// ride_inquiry only: the passenger who asked, and both names, as each of the two
	// sees the chat (the group's name is the other person's)
	PassengerId   string `json:"passengerId,omitempty"`
	PassengerName string `json:"passengerName,omitempty"`
	DriverName    string `json:"driverName,omitempty"`
	Blocked       bool   `json:"blocked,omitempty"`
	// owner, approved, pending or none
	MyStatus        string `json:"myStatus"`
	MemberCount     int64  `json:"memberCount"`
	PendingRequests int64  `json:"pendingRequests,omitempty"`
	UnreadCount     int64  `json:"unreadCount"`
	// how far the caller has read, and the first message of somebody else after that
	// (0 if none): the app draws its "unread messages" line above it
	LastReadSeq    int64                  `json:"lastReadSeq"`
	FirstUnreadSeq int64                  `json:"firstUnreadSeq"`
	LastMessage    *utils.ChatMessageView `json:"lastMessage,omitempty"`
	CreatedAt      time.Time              `json:"createdAt"`
}

type MemberItem struct {
	UserId string `json:"userId"`
	Name   string `json:"name"`
	// only the owner sees numbers
	Mobile string `json:"mobile,omitempty"`
	Role   string `json:"role"`
	Owner  bool   `json:"owner"`
}

type LinkedShift struct {
	ShiftId   string `json:"shiftId"`
	Name      string `json:"name"`
	StartTime string `json:"startTime"`
	EndTime   string `json:"endTime"`
}

type GroupDetailResponse struct {
	Group   GroupSummary  `json:"group"`
	Members []MemberItem  `json:"members,omitempty"`
	Shifts  []LinkedShift `json:"shifts,omitempty"`
}

type JoinRequestItem struct {
	RequestId   string    `json:"requestId"`
	UserId      string    `json:"userId"`
	Name        string    `json:"name"`
	Mobile      string    `json:"mobile"`
	Role        string    `json:"role"`
	RequestedAt time.Time `json:"requestedAt"`
}

type CandidateItem struct {
	UserId string `json:"userId"`
	Name   string `json:"name"`
	Mobile string `json:"mobile"`
	Role   string `json:"role"`
	// they have asked to join and are waiting
	Requested bool `json:"requested"`
}

type DecisionResult struct {
	RequestId string `json:"requestId"`
	Approved  bool   `json:"approved"`
	Applied   bool   `json:"applied"`
	Reason    string `json:"reason,omitempty"`
}

type PollVoter struct {
	UserId string `json:"userId"`
	Name   string `json:"name"`
}

type PollOptionView struct {
	Id     string      `json:"id"`
	Text   string      `json:"text"`
	Time   string      `json:"time"`
	Lat    float64     `json:"lat"`
	Lng    float64     `json:"lng"`
	Votes  int         `json:"votes"`
	Voters []PollVoter `json:"voters"`
}

type PollView struct {
	Id             string           `json:"id"`
	GroupId        string           `json:"groupId"`
	Question       string           `json:"question"`
	VehicleId      string           `json:"vehicleId"`
	VehicleNumber  string           `json:"vehicleNumber"`
	DriverId       string           `json:"driverId"`
	DriverName     string           `json:"driverName"`
	TotalSeats     int              `json:"totalSeats"`
	RemainingSeats int              `json:"remainingSeats"`
	Open           bool             `json:"open"`
	ClosesAt       string           `json:"closesAt,omitempty"`
	ShiftId        string           `json:"shiftId,omitempty"`
	MyOptionId     string           `json:"myOptionId,omitempty"`
	Options        []PollOptionView `json:"options"`
	CreatedAt      time.Time        `json:"createdAt"`
}

type MessagesResponse struct {
	// oldest first
	Messages []utils.ChatMessageView `json:"messages"`
	// the polls the messages of this page carry, as they stand now
	Polls   []PollView `json:"polls"`
	HasMore bool       `json:"hasMore"`
	// as they stood before this call; opening a chat reads nothing by itself, the app
	// sends /chat/read once the person has seen the messages
	LastReadSeq    int64 `json:"lastReadSeq"`
	FirstUnreadSeq int64 `json:"firstUnreadSeq"`
}

type TemplateItem struct {
	Id        string            `json:"id"`
	Name      string            `json:"name"`
	Question  string            `json:"question"`
	VehicleId string            `json:"vehicleId"`
	DriverId  string            `json:"driverId"`
	Options   []PollOptionInput `json:"options"`
	CreatedAt time.Time         `json:"createdAt"`
}

// groupAccess is a group together with what the caller is to it.
type groupAccess struct {
	GroupID     string
	GroupName   string
	Description string
	ServiceID   string
	ServiceName string
	OwnerID     string
	MemberCount int64
	// set on the chat of a carpool ride
	RideID string
	// set as well on the one to one chat of a passenger who has not booked
	PassengerID   string
	PassengerName string
	DriverName    string
	Blocked       bool
	// the caller's open member row, empty when they have none
	MyStatus        string
	PendingRequests int64
	CreatedAt       time.Time
	// owner, approved, pending or none
	Standing string `gorm:"-"`
}
