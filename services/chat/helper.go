package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// withDB hands out the database bound to the request and its timeout.
func withDB(ctx context.Context) (*gorm.DB, context.CancelFunc) {
	bounded, cancel := context.WithTimeout(ctx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)

	return database.DatabaseConn.Postgres.WithContext(bounded), cancel
}

func isNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}

////////////////////////////// WHO MAY DO WHAT //////////////////////////////

// ownedService is the active service of a driver who is still allowed to drive.
func ownedService(db *gorm.DB, userId string) (service postgress.PickDropService, err error) {
	err = db.Where("owner_driver_id = ?", userId).
		Where("status = ?", constants.Status_Active).
		Where(`EXISTS (SELECT 1 FROM users u JOIN user_roles r ON r.user_id = u.id AND r.role = ?
			WHERE u.id = ? AND u.status = ? AND r.status = ?)`,
			constants.Role_Driver, userId, constants.Status_Active, constants.Status_Active).
		Take(&service).Error
	if isNotFound(err) {
		err = utils.Refuse(constants.Chat_Owner_Only)
	}

	return
}

// serviceMemberRole is the side of a service an approved member is on, empty for
// somebody who is not one. Somebody on both counts as a passenger, who can vote.
func serviceMemberRole(db *gorm.DB, serviceId, userId string) (role string, err error) {
	err = db.Raw(`
		SELECT side.role FROM (
			SELECT 'passenger' AS role, 1 AS rank FROM pick_drop_passengers
				WHERE service_id = ? AND passenger_id = ? AND status = 'approved'
			UNION ALL
			SELECT 'driver', 2 FROM pick_drop_drivers
				WHERE service_id = ? AND driver_id = ? AND status = 'approved'
		) side
		JOIN user_roles r ON r.user_id = ? AND r.role = side.role AND r.status = 'active'
		JOIN users u ON u.id = r.user_id AND u.status = 'active'
		ORDER BY side.rank LIMIT 1`,
		serviceId, userId, serviceId, userId, userId).Scan(&role).Error

	return
}

// groupQuery reads groups with their service and the caller's open row in each.
func groupQuery(db *gorm.DB, userId string) *gorm.DB {
	return db.Table("chat_groups AS g").
		Select(`g.id AS group_id, g.name AS group_name, g.description, g.service_id,
			s.name AS service_name, s.owner_driver_id AS owner_id, g.created_at,
			(SELECT COUNT(*) FROM chat_group_members m WHERE m.group_id = g.id AND `+database.ChatMemberStandsCondition()+`) AS member_count,
			(SELECT COUNT(*) FROM chat_group_members q WHERE q.group_id = g.id AND q.status = 'pending') AS pending_requests,
			COALESCE((SELECT m.status FROM chat_group_members m WHERE m.group_id = g.id AND m.user_id = ?
				AND (m.status = 'pending' OR (`+database.ChatMemberStandsCondition()+`)) LIMIT 1), '') AS my_status`, userId).
		Joins("JOIN pick_drop_services s ON s.id = g.service_id AND s.status = ?", constants.Status_Active).
		Where("g.status = ?", constants.Chat_Group_Status_Active)
}

func standingOf(access groupAccess, userId string) string {
	if access.OwnerID == userId {
		return constants.Chat_Standing_Owner
	}

	if utils.IsStringEmpty(access.MyStatus) {
		return constants.Chat_Standing_None
	}

	return access.MyStatus
}

// accessTo reads a group as this user sees it. A group of a service they have nothing
// to do with does not exist for them.
func accessTo(db *gorm.DB, userId, groupId string) (access groupAccess, err error) {
	err = groupQuery(db, userId).Where("g.id = ?", groupId).Take(&access).Error
	if err != nil {
		// the chat of a ride belongs to no service, so the query above never finds it
		if isNotFound(err) {
			return rideAccess(db, userId, groupId)
		}
		return
	}

	if access.OwnerID == userId {
		if _, err = ownedService(db, userId); err != nil {
			return
		}
		access.Standing = constants.Chat_Standing_Owner
		return
	}

	role, err := serviceMemberRole(db, access.ServiceID, userId)
	if err != nil {
		return
	}
	if utils.IsStringEmpty(role) {
		err = utils.Refuse(constants.Chat_Group_Not_Found)
		return
	}

	access.Standing = standingOf(access, userId)

	return
}

// memberAccess is accessTo for what only somebody in the group may do.
func memberAccess(db *gorm.DB, userId, groupId string) (access groupAccess, err error) {
	if access, err = accessTo(db, userId, groupId); err != nil {
		return
	}

	if access.Standing != constants.Chat_Standing_Owner && access.Standing != constants.Chat_Member_Approved {
		err = utils.Refuse(constants.Chat_Not_Member)
	}

	return
}

// ownerAccess is accessTo for what only the owner of the service may do.
func ownerAccess(db *gorm.DB, userId, groupId string) (access groupAccess, err error) {
	if access, err = accessTo(db, userId, groupId); err != nil {
		return
	}

	// the driver of a ride is its owner for deleting what others wrote, nothing else
	if !utils.IsStringEmpty(access.RideID) {
		err = utils.Refuse(constants.Chat_Ride_Group)
	} else if access.Standing != constants.Chat_Standing_Owner {
		err = utils.Refuse(constants.Chat_Owner_Only)
	}

	return
}

func userName(db *gorm.DB, userId string) (name string) {
	if utils.IsStringEmpty(userId) {
		return ""
	}

	if err := db.Raw(`SELECT COALESCE((SELECT name FROM users WHERE id = ?), (SELECT name FROM del_users WHERE id = ?), '')`,
		userId, userId).Scan(&name).Error; err != nil {
		logger.LogError(constants.DEFAULT_SESSION, err)
	}

	return
}

func userNames(db *gorm.DB, userIds []string) (names map[string]string, err error) {
	names = map[string]string{}
	if len(userIds) == 0 {
		return
	}

	var rows []struct {
		ID   string
		Name string
	}
	if err = db.Raw(`SELECT id, name FROM users WHERE id IN ? UNION SELECT id, name FROM del_users WHERE id IN ?`,
		userIds, userIds).Scan(&rows).Error; err != nil {
		return
	}

	for _, row := range rows {
		names[row.ID] = row.Name
	}

	return
}

////////////////////////////// GROUPS AND MEMBERS //////////////////////////////

func newMember(groupId, userId, role, status, decidedBy string) postgress.ChatGroupMember {
	now := time.Now()
	member := postgress.ChatGroupMember{
		ID:          database.GenerateUUID(),
		GroupID:     groupId,
		UserID:      userId,
		Role:        role,
		Status:      status,
		RequestedAt: now,
	}

	if status == constants.Chat_Member_Approved {
		member.DecidedBy = decidedBy
		member.DecidedAt = &now
	}

	return member
}

// addMembers puts service members into a group, approving whoever had asked already,
// and returns those who were not in it before.
func addMembers(tx *gorm.DB, serviceId, groupId, ownerId string, userIds []string) (added []postgress.ChatGroupMember, err error) {
	for _, userId := range userIds {
		if userId == ownerId {
			continue
		}

		role, e := serviceMemberRole(tx, serviceId, userId)
		if e != nil {
			return nil, e
		}
		if utils.IsStringEmpty(role) {
			name := userName(tx, userId)
			if utils.IsStringEmpty(name) {
				name = userId
			}
			return nil, utils.Refuse(fmt.Sprintf(constants.Chat_Not_Service_Member, name))
		}

		var open postgress.ChatGroupMember
		e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("group_id = ? AND user_id = ?", groupId, userId).
			Where("status IN ?", []string{constants.Chat_Member_Pending, constants.Chat_Member_Approved}).
			Take(&open).Error
		if e != nil && !isNotFound(e) {
			return nil, e
		}

		now := time.Now()
		if e == nil {
			// somebody who left the service on one side and came back on the other
			// keeps the row, on the side they are on now
			if open.Status == constants.Chat_Member_Approved && open.Role == role {
				continue
			}
			if e = tx.Model(&postgress.ChatGroupMember{}).Where("id = ?", open.ID).Updates(map[string]interface{}{
				"status": constants.Chat_Member_Approved, "role": role, "decided_by": ownerId, "decided_at": &now, "updated_at": now,
			}).Error; e != nil {
				return nil, e
			}
			open.Role = role
			added = append(added, open)
			continue
		}

		member := newMember(groupId, userId, role, constants.Chat_Member_Approved, ownerId)
		if e = tx.Create(&member).Error; e != nil {
			return nil, e
		}
		added = append(added, member)
	}

	return added, nil
}

// endMember closes somebody's open row in a group, if it is in one of these states.
func endMember(db *gorm.DB, groupId, userId, endedBy, status string, from ...string) (member postgress.ChatGroupMember, err error) {
	now := time.Now()
	result := db.Model(&member).Clauses(clause.Returning{}).
		Where("group_id = ? AND user_id = ?", groupId, userId).
		Where("status IN ?", from).
		Updates(map[string]interface{}{"status": status, "ended_by": endedBy, "ended_at": &now, "updated_at": now})
	if result.Error != nil {
		return member, result.Error
	}
	if result.RowsAffected == 0 {
		return member, utils.Refuse(constants.Chat_Request_Not_Found)
	}

	return member, nil
}

func listMembers(db *gorm.DB, access groupAccess, withNumbers bool) (members []MemberItem, err error) {
	var rows []struct {
		UserID string
		Name   string
		Mobile string
		Role   string
		Owner  bool
	}

	// a sub account has no number of its own, its parent is the one to call
	err = db.Raw(`
		SELECT u.id AS user_id, u.name, COALESCE(u.mobile, '') AS mobile, 'driver' AS role, true AS owner
		FROM users u WHERE u.id = ?
		UNION ALL
		(SELECT u.id, u.name, COALESCE(u.mobile, parents.mobile, ''), m.role, false
		FROM chat_group_members m
		JOIN chat_groups g ON g.id = m.group_id
		JOIN users u ON u.id = m.user_id
		LEFT JOIN users parents ON parents.id = u.parent_id
		WHERE g.id = ? AND `+database.ChatMemberStandsCondition()+`
		ORDER BY u.name)`, access.OwnerID, access.GroupID).Scan(&rows).Error
	if err != nil {
		return
	}

	for _, row := range rows {
		item := MemberItem{UserId: row.UserID, Name: row.Name, Role: row.Role, Owner: row.Owner}
		if withNumbers {
			item.Mobile = row.Mobile
		}
		members = append(members, item)
	}

	return
}

func linkedShifts(db *gorm.DB, groupId string) (shifts []LinkedShift, err error) {
	err = db.Raw(`
		SELECT s.id AS shift_id, s.name, s.start_time, s.end_time
		FROM chat_group_shifts l
		JOIN shifts s ON s.id = l.shift_id
		WHERE l.group_id = ? AND s.status = ?
		ORDER BY s.start_time`, groupId, constants.Shift_Status_Active).Scan(&shifts).Error

	return
}

////////////////////////////// MESSAGES //////////////////////////////

func messageViews(db *gorm.DB, messages []postgress.ChatMessage) (views []utils.ChatMessageView, err error) {
	senders := []string{}
	for _, message := range messages {
		if !utils.IsStringEmpty(message.SenderID) && !slices.Contains(senders, message.SenderID) {
			senders = append(senders, message.SenderID)
		}
	}

	names, err := userNames(db, senders)
	if err != nil {
		return
	}

	views = make([]utils.ChatMessageView, 0, len(messages))
	for _, message := range messages {
		views = append(views, utils.ChatMessageViewOf(message, names[message.SenderID]))
	}

	return
}

// readMessages is one page of a group, oldest first: what came after a sequence number,
// to catch up, or what came before one, to scroll back. Neither gives the newest.
func readMessages(db *gorm.DB, groupId string, before, after int64, limit int) (messages []postgress.ChatMessage, hasMore bool, err error) {
	query := db.Where("group_id = ?", groupId)

	if after > 0 {
		query = query.Where("seq > ?", after).Order("seq ASC")
	} else {
		if before > 0 {
			query = query.Where("seq < ?", before)
		}
		query = query.Order("seq DESC")
	}

	if err = query.Limit(limit + 1).Find(&messages).Error; err != nil {
		return
	}

	if hasMore = len(messages) > limit; hasMore {
		messages = messages[:limit]
	}

	if after == 0 {
		slices.Reverse(messages)
	}

	return
}

////////////////////////////// POLLS //////////////////////////////

func pollOpen(poll postgress.ChatPoll) bool {
	return poll.Status == constants.Chat_Poll_Open && (poll.ClosesAt == nil || time.Now().Before(*poll.ClosesAt))
}

// pollFor reads a poll for somebody who is in its group.
func pollFor(db *gorm.DB, userId, pollId string) (poll postgress.ChatPoll, access groupAccess, err error) {
	if err = db.Where("id = ?", pollId).Take(&poll).Error; err != nil {
		if isNotFound(err) {
			err = utils.Refuse(constants.Chat_Poll_Not_Found)
		}
		return
	}

	access, err = memberAccess(db, userId, poll.GroupID)

	return
}

func pollView(db *gorm.DB, poll postgress.ChatPoll, userId string) (view PollView, err error) {
	var vehicle postgress.Vehicle
	if err = db.Where("id = ?", poll.VehicleID).Take(&vehicle).Error; err != nil && !isNotFound(err) {
		return
	}

	var options []postgress.ChatPollOption
	if err = db.Where("poll_id = ?", poll.ID).Order("time, position").Find(&options).Error; err != nil {
		return
	}

	votes, err := database.ChatPollVotes(db, poll.ID)
	if err != nil {
		return
	}

	view = PollView{
		Id:            poll.ID,
		GroupId:       poll.GroupID,
		Question:      poll.Question,
		VehicleId:     poll.VehicleID,
		VehicleNumber: vehicle.VehicleNumber,
		DriverId:      poll.DriverID,
		DriverName:    userName(db, poll.DriverID),
		TotalSeats:    vehicle.NumberOfSeats,
		Open:          pollOpen(poll),
		ShiftId:       poll.ShiftID,
		Options:       make([]PollOptionView, 0, len(options)),
		CreatedAt:     poll.CreatedAt,
	}
	if poll.ClosesAt != nil {
		view.ClosesAt = poll.ClosesAt.In(constants.Business_Location).Format(constants.Minute_Datetime_Layout)
	}
	view.RemainingSeats = max(vehicle.NumberOfSeats-len(votes), 0)

	for _, option := range options {
		item := PollOptionView{
			Id: option.ID, Text: option.Text, Time: option.Time, Lat: option.Lat, Lng: option.Lng,
			Voters: []PollVoter{},
		}
		for _, vote := range votes {
			if vote.OptionID != option.ID {
				continue
			}
			item.Voters = append(item.Voters, PollVoter{UserId: vote.UserID, Name: vote.UserName})
			if vote.UserID == userId {
				view.MyOptionId = option.ID
			}
		}
		item.Votes = len(item.Voters)
		view.Options = append(view.Options, item)
	}

	return
}

// checkPollVehicle requires a vehicle approved in the service with its seats recorded,
// and a driver, when one is named, who can drive the service's shifts.
func checkPollVehicle(db *gorm.DB, service postgress.PickDropService, vehicleId, driverId string) error {
	if !utils.IsStringEmpty(vehicleId) {
		var seats int
		result := db.Raw(`
			SELECT v.number_of_seats FROM pick_drop_vehicles p
			JOIN vehicles v ON v.id = p.vehicle_id
			WHERE p.service_id = ? AND p.vehicle_id = ? AND p.status = ?`,
			service.ID, vehicleId, constants.Membership_Status_Approved).Scan(&seats)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return utils.Refuse(fmt.Sprintf(constants.Invalid_Data, "vehicle, it is not an approved vehicle of the service"))
		}
		if seats <= 0 {
			return utils.Refuse(fmt.Sprintf(constants.Invalid_Data, "vehicle, its number of seats has to be set first"))
		}
	}

	if utils.IsStringEmpty(driverId) || driverId == service.OwnerDriverID {
		return nil
	}

	var count int64
	if err := db.Model(&postgress.PickDropDriver{}).
		Where("service_id = ? AND driver_id = ?", service.ID, driverId).
		Where("status = ? AND join_type = ?", constants.Membership_Status_Approved, constants.Join_Type_Driver).
		Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return utils.Refuse(fmt.Sprintf(constants.Invalid_Data, "driver, they are not an approved driver of the service"))
	}

	return nil
}

func templateItem(template postgress.ChatPollTemplate) TemplateItem {
	item := TemplateItem{
		Id:        template.ID,
		Name:      template.Name,
		Question:  template.Question,
		VehicleId: template.VehicleID,
		DriverId:  template.DriverID,
		Options:   []PollOptionInput{},
		CreatedAt: template.CreatedAt,
	}

	if err := json.Unmarshal([]byte(template.Options), &item.Options); err != nil {
		logger.LogError(constants.DEFAULT_SESSION, "unreadable poll template "+template.ID+": "+err.Error())
	}

	return item
}

func saveTemplate(tx *gorm.DB, ownerId, groupId, name, question, vehicleId, driverId string, options []PollOptionInput) (template postgress.ChatPollTemplate, err error) {
	var count int64
	if err = tx.Model(&postgress.ChatPollTemplate{}).Where("group_id = ?", groupId).Count(&count).Error; err != nil {
		return
	}
	if count >= constants.Chat_Templates_Per_Group {
		err = utils.Refuse(fmt.Sprintf(constants.Chat_Limit_Reached, constants.Chat_Templates_Per_Group, "templates in a group"))
		return
	}

	encoded, err := json.Marshal(options)
	if err != nil {
		return
	}

	template = postgress.ChatPollTemplate{
		ID:        database.GenerateUUID(),
		GroupID:   groupId,
		Name:      name,
		Question:  question,
		VehicleID: vehicleId,
		DriverID:  driverId,
		Options:   string(encoded),
		CreatedBy: ownerId,
	}
	err = tx.Create(&template).Error

	return
}

func templateOf(db *gorm.DB, groupId, templateId string) (template postgress.ChatPollTemplate, err error) {
	err = db.Where("id = ? AND group_id = ?", templateId, groupId).Take(&template).Error
	if isNotFound(err) {
		err = utils.Refuse(constants.Chat_Template_Not_Found)
	}

	return
}

////////////////////////////// RIDE CHATS //////////////////////////////

// rideStanding is what somebody is to a ride: owner for its driver, approved for whoever
// holds a seat, found by the number the seat was booked with, none for anybody else.
func rideStanding(db *gorm.DB, userId string, ride postgress.Ride) (standing string, err error) {
	if ride.DriverID == userId {
		return constants.Chat_Standing_Owner, nil
	}

	var seats int64
	err = db.Table("ride_bookings").
		Joins("JOIN users ON users.mobile = ride_bookings.mobile_number AND users.status = ?", constants.Status_Active).
		Where("ride_bookings.ride_id = ? AND users.id = ?", ride.ID, userId).
		Count(&seats).Error
	if err != nil {
		return constants.Chat_Standing_None, err
	}

	// a sub account has no number: it holds the seats its parent booked in its name
	if seats == 0 {
		err = db.Raw(`
			SELECT COUNT(*) FROM ride_bookings b
			JOIN users parent ON parent.mobile = b.mobile_number AND parent.status = 'active'
			JOIN users child ON child.parent_id = parent.id AND child.status = 'active'
			WHERE b.ride_id = ? AND child.id = ? AND `+database.RideSeatIsChilds, ride.ID, userId).Scan(&seats).Error
	}
	if err != nil || seats == 0 {
		return constants.Chat_Standing_None, err
	}

	return constants.Chat_Member_Approved, nil
}

// rideChatName is what a ride's chat is called, worked out when it is read so that an
// edited ride is not left under its old route.
func rideChatName(ride postgress.Ride) (name, description string) {
	return ride.StartLocation + " → " + ride.EndLocation, "Departs " + ride.StartDatetime
}

// rideAccess reads the chat of a ride as this user sees it. It exists for the ride's
// driver and the people holding a seat on it, for as long as the ride is open: anybody
// else, and anything once the ride is over, is a group that does not exist.
func rideAccess(db *gorm.DB, userId, groupId string) (access groupAccess, err error) {
	missing := utils.Refuse(constants.Chat_Group_Not_Found)

	var group postgress.ChatGroup
	if err = db.Where("id = ? AND ride_id <> '' AND status = ?", groupId, constants.Chat_Group_Status_Active).Take(&group).Error; err != nil {
		if isNotFound(err) {
			err = missing
		}
		return
	}

	var ride postgress.Ride
	if err = db.Where("id = ? AND is_active = ?", group.RideID, true).Take(&ride).Error; err != nil {
		if isNotFound(err) {
			err = missing
		}
		return
	}

	if !utils.IsStringEmpty(group.PassengerID) {
		return inquiryAccess(db, userId, group, ride)
	}

	standing, err := rideStanding(db, userId, ride)
	if err != nil {
		return
	}
	if standing == constants.Chat_Standing_None {
		return access, missing
	}

	audience, err := database.ChatAudience(db, group.ID)
	if err != nil {
		return
	}

	name, description := rideChatName(ride)

	return groupAccess{
		GroupID:     group.ID,
		GroupName:   name,
		Description: description,
		OwnerID:     ride.DriverID,
		RideID:      ride.ID,
		// summaryOf counts the owner on top of the members
		MemberCount: int64(max(len(audience)-1, 0)),
		CreatedAt:   group.CreatedAt,
		MyStatus:    standing,
		Standing:    standing,
	}, nil
}

// inquiryAccess reads the chat of a passenger who has not booked as one of its two people
// sees it: the driver is its owner, the passenger who asked is approved, and the group is
// named after the other one. Anybody else finds no such group.
func inquiryAccess(db *gorm.DB, userId string, group postgress.ChatGroup, ride postgress.Ride) (access groupAccess, err error) {
	var standing string
	switch userId {
	case ride.DriverID:
		standing = constants.Chat_Standing_Owner
	case group.PassengerID:
		standing = constants.Chat_Member_Approved
	default:
		return access, utils.Refuse(constants.Chat_Group_Not_Found)
	}

	audience, err := database.ChatAudience(db, group.ID)
	if err != nil {
		return
	}
	// somebody who closed their account or lost their driving role is gone from the chat
	if len(audience) < 2 || !slices.Contains(utils.ChatSocketUserIds(audience), userId) {
		return access, utils.Refuse(constants.Chat_Group_Not_Found)
	}

	driverName, passengerName := userName(db, ride.DriverID), userName(db, group.PassengerID)
	name := driverName
	if standing == constants.Chat_Standing_Owner {
		name = passengerName
	}
	_, description := rideChatName(ride)

	return groupAccess{
		GroupID:       group.ID,
		GroupName:     name,
		Description:   description,
		OwnerID:       ride.DriverID,
		RideID:        ride.ID,
		PassengerID:   group.PassengerID,
		PassengerName: passengerName,
		DriverName:    driverName,
		Blocked:       group.BlockedAt != nil,
		// summaryOf counts the owner on top of the members
		MemberCount: 1,
		CreatedAt:   group.CreatedAt,
		MyStatus:    standing,
		Standing:    standing,
	}, nil
}

// inquiryRefusal is a refusal of the inquiry routes, with the code the app switches on.
func inquiryRefusal(code, message string) error {
	return constants.RefuseWithCode(code, message)
}

// startInquiry opens the chat of a passenger who has not booked with a ride's driver, or
// gives the one they already have. The ride's row is held while it is made, so a ride
// closing at the same moment either archives the new chat or is seen as over.
func startInquiry(db *gorm.DB, userId, rideId string) (groupId string, err error) {
	err = db.Transaction(func(tx *gorm.DB) error {
		var ride postgress.Ride
		if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id = ?", rideId).Take(&ride).Error; e != nil {
			if isNotFound(e) {
				return inquiryRefusal(constants.Chat_Code_Ride_Not_Found, constants.Chat_Inquiry_Ride_Missing)
			}
			return e
		}

		if !ride.IsActive || rideStarted(ride) {
			return inquiryRefusal(constants.Chat_Code_Ride_Closed, constants.Chat_Inquiry_Ride_Closed)
		}
		if ride.DriverID == userId {
			return inquiryRefusal(constants.Chat_Code_Own_Ride, constants.Chat_Inquiry_Own_Ride)
		}

		standing, e := rideStanding(tx, userId, ride)
		if e != nil {
			return e
		}
		if standing != constants.Chat_Standing_None {
			return inquiryRefusal(constants.Chat_Code_Already_Booked, constants.Chat_Inquiry_Booked)
		}

		var existing postgress.ChatGroup
		e = tx.Where("ride_id = ? AND passenger_id = ?", ride.ID, userId).Take(&existing).Error
		if e != nil && !isNotFound(e) {
			return e
		}
		if e == nil {
			if existing.BlockedAt != nil {
				return inquiryRefusal(constants.Chat_Code_Blocked, constants.Chat_Inquiry_Blocked)
			}
			groupId = existing.ID
			return nil
		}

		// one passenger opening many chats at once is counted one at a time
		if e = tx.Exec(`SELECT pg_advisory_xact_lock(hashtext(?))`, "inquiry:"+userId).Error; e != nil {
			return e
		}
		var recent int64
		if e = tx.Raw(`
			SELECT (SELECT COUNT(*) FROM chat_groups WHERE passenger_id = ? AND created_at > now() - make_interval(hours => ?))
				+ (SELECT COUNT(*) FROM del_chat_groups WHERE passenger_id = ? AND created_at > now() - make_interval(hours => ?))`,
			userId, constants.Chat_Inquiry_Window_Hours, userId, constants.Chat_Inquiry_Window_Hours).Scan(&recent).Error; e != nil {
			return e
		}
		if recent >= constants.Chat_Inquiry_Limit {
			return inquiryRefusal(constants.Chat_Code_Rate_Limited, constants.Chat_Inquiry_Limited)
		}

		name, description := rideChatName(ride)
		if e = tx.Exec(`
			INSERT INTO chat_groups (id, service_id, ride_id, passenger_id, name, description, status, created_by, created_at, updated_at)
			VALUES (?, '', ?, ?, ?, ?, ?, ?, now(), now())
			ON CONFLICT (ride_id, passenger_id) WHERE passenger_id <> '' DO NOTHING`,
			database.GenerateUUID(), ride.ID, userId, name, description, constants.Chat_Group_Status_Active, ride.DriverID).Error; e != nil {
			return e
		}

		return tx.Model(&postgress.ChatGroup{}).Where("ride_id = ? AND passenger_id = ?", ride.ID, userId).Pluck("id", &groupId).Error
	})

	return
}

// rideStarted is whether a ride has left already. An unreadable time counts as started,
// nobody asks about a ride whose time is not known.
func rideStarted(ride postgress.Ride) bool {
	start, err := time.ParseInLocation(constants.DateTimeLayout, ride.StartDatetime, constants.Business_Location)

	return err != nil || !start.After(time.Now())
}

// ensureRideChat opens the chat of a ride the caller drives or has a seat on, if it is
// not open yet, and gives its group id. It waits for somebody to have booked, a ride
// nobody is on has nobody to talk to. The ride's row is held while the group is made,
// so a ride closing at the same moment either archives the new chat or is seen as over.
func ensureRideChat(db *gorm.DB, userId, rideId string) (groupId string, err error) {
	missing := inquiryRefusal(constants.Chat_Code_Ride_Not_Found, constants.Chat_Ride_Not_Found)

	err = db.Transaction(func(tx *gorm.DB) error {
		var ride postgress.Ride
		if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).
			Where("id = ? AND is_active = ?", rideId, true).Take(&ride).Error; e != nil {
			if isNotFound(e) {
				return missing
			}
			return e
		}

		standing, e := rideStanding(tx, userId, ride)
		if e != nil {
			return e
		}
		if standing == constants.Chat_Standing_None {
			return inquiryRefusal(constants.Chat_Code_Not_Booked, constants.Chat_Inquiry_Not_Booked)
		}

		var seats int64
		if e = tx.Table("ride_bookings").Where("ride_id = ?", ride.ID).Count(&seats).Error; e != nil {
			return e
		}
		if seats == 0 {
			return missing
		}

		name, description := rideChatName(ride)
		if e = tx.Exec(`
			INSERT INTO chat_groups (id, service_id, ride_id, name, description, status, created_by, created_at, updated_at)
			VALUES (?, '', ?, ?, ?, ?, ?, now(), now())
			ON CONFLICT (ride_id) WHERE ride_id <> '' AND passenger_id = '' DO NOTHING`,
			database.GenerateUUID(), ride.ID, name, description, constants.Chat_Group_Status_Active, ride.DriverID).Error; e != nil {
			return e
		}

		return tx.Model(&postgress.ChatGroup{}).Where("ride_id = ? AND passenger_id = ''", ride.ID).Pluck("id", &groupId).Error
	})

	return
}

// listRideMembers is the driver and the people on a ride. Only the driver sees numbers.
func listRideMembers(db *gorm.DB, access groupAccess, withNumbers bool) (members []MemberItem, err error) {
	audience, err := database.ChatAudience(db, access.GroupID)
	if err != nil {
		return
	}

	ids := utils.ChatSocketUserIds(audience)
	var rows []struct {
		ID     string
		Name   string
		Mobile string
	}
	if err = db.Table("users").Select("id, name, COALESCE(mobile, '') AS mobile").Where("id IN ?", ids).Order("name").Scan(&rows).Error; err != nil {
		return
	}

	for _, row := range rows {
		item := MemberItem{UserId: row.ID, Name: row.Name, Role: constants.Role_Passenger, Owner: row.ID == access.OwnerID}
		if item.Owner {
			item.Role = constants.Role_Driver
			// the driver comes first
			members = append([]MemberItem{item}, members...)
			continue
		}
		if withNumbers {
			item.Mobile = row.Mobile
		}
		members = append(members, item)
	}

	return
}
