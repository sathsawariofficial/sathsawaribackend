package socket

import (
	"errors"
	"rideshare/pkgs/database/redis"
	"rideshare/pkgs/middleware"
	"time"

	"context"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
)

func LocationSearch(ctx context.Context, sessionId, requestId string, reqType string, requestBytes []byte) any {
	logger.LogInfo("Request received in LocationSearch", sessionId)

	var request LocationSearchRequest
	err := json.Unmarshal(requestBytes, &request)
	if err != nil {
		logger.LogError(sessionId, err)
		return utils.GeneralSocketResp(sessionId, http.StatusBadRequest, fmt.Sprintf(constants.Invalid_Data, "Request"))
	}

	locations, err := utils.SearchLocations(request.Place, request.UserLat, request.UserLng)
	if err != nil {
		logger.LogError(sessionId, err)

		locErr := database.SaveMissingLocation(ctx, postgress.MissingLocations{
			DeviceId: request.DeviceId,
			Place:    request.Place,
			UserLat:  request.UserLat,
			UserLng:  request.UserLng,
		})
		if locErr != nil {
			logger.LogError(sessionId, locErr)
		}

		// the search itself failed, which is ours to fix and not the caller's. Finding
		// nothing is not a failure, it is answered below with an empty list.
		return utils.GeneralSocketResp(sessionId, http.StatusServiceUnavailable, constants.Place_Search_Unavailable)
	}

	if len(locations) == 0 {
		locErr := database.SaveMissingLocation(ctx, postgress.MissingLocations{
			DeviceId: request.DeviceId,
			Place:    request.Place,
			UserLat:  request.UserLat,
			UserLng:  request.UserLng,
		})
		if locErr != nil {
			logger.LogError(sessionId, locErr)
		}
	}

	resp := locationSearchResponse(locations)

	logger.LogInfo("Response returned from LocationSearch", sessionId)
	logger.LogDebug("Response returned from LocationSearch", sessionId, resp)

	return resp
}

const chatWriteTimeout = 10 * time.Second

var chat = &chatHub{clients: map[string]map[*chatClient]bool{}}

// StartChatHub listens for what happens in any group, through whichever server it
// happened, and hands it to the sockets open here.
func StartChatHub() {
	go redis.ProcessChatEvents(database.DatabaseConn.RedisConn, chat.deliver)
}

// openChatClient signs a socket in from its first frame and registers it.
func openChatClient(ctx context.Context, sessionId string, conn *websocket.Conn, frame ChatRequestFrame) (*chatClient, error) {
	userId, encryptedUserId, err := middleware.SocketSession(ctx, sessionId, frame.Token)
	if err != nil {
		return nil, err
	}

	client := &chatClient{
		conn:            conn,
		send:            make(chan []byte, constants.Chat_Socket_Send_Buffer),
		userId:          userId,
		encryptedUserId: encryptedUserId,
		ids:             []string{userId},
	}

	// a sub account has no phone of its own, its parent's app hears for it
	subAccounts, err := database.GetSubAccounts(ctx, userId)
	if err != nil {
		logger.LogError(sessionId, err)
	}
	for _, account := range subAccounts {
		if account.Status == constants.Status_Active {
			client.ids = append(client.ids, account.ID)
		}
	}

	if !chat.add(client) {
		return nil, errors.New("too many connections are open for this account")
	}

	return client, nil
}
