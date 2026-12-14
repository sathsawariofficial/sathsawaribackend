package redis

import "encoding/json"

type NotificationRequest struct {
	NotificationType string
	Token            string
	Title            string
	Message          string
	UserType         string
	UserId           string
	Data             map[string]string
}

// ChatEvent is one thing to hand to the chat sockets of the listed users. Frame is the
// json a socket is sent as it stands.
type ChatEvent struct {
	UserIds []string
	Frame   json.RawMessage
}
