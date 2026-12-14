package redis

import (
	"encoding/json"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"

	"github.com/go-redis/redis"
)

func SendNotification(rdb *redis.Client, data NotificationRequest) {
	err := PublishMessage(rdb, NOTIFICATION_CHANNEL, data)
	if err != nil {
		logger.LogError(constants.DEFAULT_SESSION, err)
	}
}

func PublishMessage(rdb *redis.Client, channel string, data any) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return err
	}

	return rdb.Publish(channel, jsonData).Err()
}

func ProcessNotifications(rdb *redis.Client, handler func(data NotificationRequest)) {
	SubscribeChannel(rdb, NOTIFICATION_CHANNEL, handler)
}

func SubscribeChannel(rdb *redis.Client, channel string, handler func(data NotificationRequest)) {
	sub := rdb.Subscribe(channel)
	ch := sub.Channel()

	for msg := range ch {
		var data NotificationRequest

		err := json.Unmarshal([]byte(msg.Payload), &data)
		if err != nil {
			logger.LogError(constants.DEFAULT_SESSION, err)
			continue
		}

		handler(data)
	}
}

// ProcessChatEvents hands every chat event published by any server to the handler, so
// that a socket hears what was said through a server it is not connected to.
func ProcessChatEvents(rdb *redis.Client, handler func(event ChatEvent)) {
	sub := rdb.Subscribe(CHAT_CHANNEL)

	for msg := range sub.Channel() {
		var event ChatEvent
		if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
			logger.LogError(constants.DEFAULT_SESSION, err)
			continue
		}

		handler(event)
	}
}
