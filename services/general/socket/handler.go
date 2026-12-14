package socket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/middleware"
	"rideshare/pkgs/utils"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

func StatsSocketHandler(w http.ResponseWriter, r *http.Request) {
	upgrader := utils.GetSocketUpgrader()

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		logger.LogError("WebSocket upgrade error:", err)
		return
	}
	defer conn.Close()

	remoteAddr := r.RemoteAddr
	logger.LogDebug("WebSocket connection established from", constants.DEFAULT_SESSION, remoteAddr)

	for {
		// Each message can have its own sessionId if needed
		sessionId := utils.RandomId()

		messageType, request, err := conn.ReadMessage()
		if err != nil {

			// Normal client disconnect
			if websocket.IsCloseError(err,
				websocket.CloseGoingAway,
				websocket.CloseNormalClosure,
			) {
				logger.LogError(sessionId, fmt.Sprintf("client disconnected: %s", err.Error()))
				break
			}

			// Abnormal closure (1006)
			if websocket.IsCloseError(err, websocket.CloseAbnormalClosure) {
				logger.LogError(sessionId, fmt.Sprintf("abnormal websocket close (1006): %s", err.Error()))
				break
			}

			// Real unexpected error (network, panic, broken pipe)
			logger.LogError(sessionId, fmt.Sprintf("read error: %s", err.Error()))
			break
		}

		logger.LogInfo("----------------------HTTP Request Recieved----------------------", sessionId)
		logger.LogInfo("Received request in StatsSocketHandler (HTTP) ", sessionId)
		logger.LogDebug2("Received request in StatsSocketHandler", sessionId, fmt.Sprintf("Request: %v", string(request)))

		response := StatsSocketMultiplexer(sessionId, request)

		if writeErr := conn.WriteMessage(messageType, []byte(response)); writeErr != nil {
			logger.LogError(sessionId, fmt.Errorf("WebSocket write error: %v", writeErr))
			break // Cannot recover from write failure
		}

		logger.LogInfo("----------------------HTTP Response Returned----------------------", sessionId)
		logger.LogInfo("Returned response from StatsSocketHandler Info (HTTP) ", sessionId)
		logger.LogDebug2("Returned response from StatsSocketHandler", sessionId, fmt.Sprintf("Response: %v", string(response)))
	}

	logger.LogDebug("WebSocket connection closed from", constants.DEFAULT_SESSION, remoteAddr)
}

/*
hanlde stats sockets
*/
func StatsSocketMultiplexer(sessionId string, request []byte) []byte {
	logger.LogInfo("Request recieved in StatsSocketMultiplexer ", sessionId, "")
	logger.LogDebug2("Request received in StatsSocketMultiplexer ", sessionId, request)

	var response []byte

	var wrapperReq StatsRequestWrapper
	err := json.Unmarshal(request, &wrapperReq)
	if err != nil {
		logger.LogError(sessionId, err)
		return utils.GeneralSocketResp(sessionId, http.StatusBadRequest, fmt.Sprintf(constants.Invalid_Data, "request is "))
	}

	ctx := context.Background()
	requestId := utils.RandomId()

	resp := middleware.SocketAuth(&ctx, constants.DEFAULT_SESSION, wrapperReq.Token)
	if resp != nil {
		return resp
	}

	var data any
	switch strings.ToUpper(wrapperReq.Type) {
	case constants.SR_PLACE_SEARCH:
		data = LocationSearch(ctx, sessionId, requestId, wrapperReq.Type, request)
	default:
		return utils.GeneralSocketResp(sessionId, http.StatusBadRequest, fmt.Sprintf(constants.Invalid_Data, "Type"))
	}

	if bVal, ok := isByteSlice(data); ok {
		response = bVal
	} else {
		response, err = json.Marshal(data)
		if err != nil {
			logger.LogError(sessionId, err)
			return utils.GeneralSocketResp(sessionId, http.StatusBadRequest, fmt.Sprintf(constants.Unable_To_Do_Job, constants.Perform_this_operation))
		}
	}

	logger.LogInfo("Response returned from StatsSocketMultiplexer ", sessionId)
	logger.LogDebug2("Response returned from StatsSocketMultiplexer", sessionId, string(response))

	return response
}

// ChatSocketHandler is the live side of chat. The client signs in with its first frame,
// {"type":"auth","token":sessionId}, and is from then on sent what happens in its
// groups. Everything is written through the REST api, so the socket carries no business
// of its own. Frame types beginning with "call." are reserved for call signalling,
// which will travel on this same connection.
func ChatSocketHandler(w http.ResponseWriter, r *http.Request) {
	sessionId := utils.RandomId()

	upgrader := utils.GetSocketUpgrader()
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		logger.LogError(sessionId, "WebSocket upgrade error: "+err.Error())
		return
	}
	defer conn.Close()

	conn.SetReadLimit(constants.Chat_Socket_Max_Frame)
	conn.SetReadDeadline(time.Now().Add(constants.Chat_Socket_Auth_Seconds * time.Second))

	var frame ChatRequestFrame
	if err = conn.ReadJSON(&frame); err != nil {
		return
	}

	var client *chatClient
	if frame.Type != "auth" {
		err = errors.New(constants.Invalid_Session)
	} else {
		client, err = openChatClient(r.Context(), sessionId, conn, frame)
	}
	if err != nil {
		logger.LogError(sessionId, "chat socket refused: "+err.Error())
		conn.WriteMessage(websocket.TextMessage, chatFrame(constants.Chat_Event_Error, map[string]string{"message": err.Error()}))
		return
	}
	defer chat.remove(client)

	done := make(chan struct{})
	defer close(done)
	go client.write(done)

	client.queue(chatFrame(constants.Chat_Event_Ready, map[string]string{"userId": client.userId}))

	// a socket that answers neither our pings nor with anything of its own is gone
	alive := func() {
		conn.SetReadDeadline(time.Now().Add(2 * constants.Chat_Socket_Ping_Seconds * time.Second))
	}
	alive()
	conn.SetPongHandler(func(string) error {
		alive()
		return nil
	})

	for {
		var next ChatRequestFrame
		if err = conn.ReadJSON(&next); err != nil {
			logger.LogDebug("chat socket closed", sessionId, err.Error())
			return
		}
		alive()

		switch {
		case next.Type == "ping":
			client.queue(chatFrame(constants.Chat_Event_Pong, nil))
		case strings.HasPrefix(next.Type, constants.Chat_Event_Call_Prefix):
			client.queue(chatFrame(constants.Chat_Event_Error, map[string]string{"message": "calls are not available yet"}))
		default:
			client.queue(chatFrame(constants.Chat_Event_Error, map[string]string{"message": fmt.Sprintf(constants.Invalid_Data, "Type")}))
		}
	}
}
