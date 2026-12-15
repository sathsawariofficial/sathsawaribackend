package socket

import (
	"context"
	"encoding/json"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database/redis"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/middleware"
	"rideshare/pkgs/utils"
	"time"

	"github.com/gorilla/websocket"
)

func isByteSlice(v interface{}) (bVal []byte, ok bool) {
	bVal, ok = v.([]byte)
	return bVal, ok
}

// chatFrame builds what is sent down a chat socket.
func chatFrame(eventType string, data any) []byte {
	frame, err := json.Marshal(utils.ChatFrame{Type: eventType, Data: data})
	if err != nil {
		logger.LogError(constants.DEFAULT_SESSION, err)
	}

	return frame
}

// queue hands a frame to a socket without waiting on it. A client too slow to keep up
// is cut off, it reconnects and catches up from the api.
func (client *chatClient) queue(frame []byte) {
	select {
	case client.send <- frame:
	default:
		client.conn.Close()
	}
}

// write is the only writer of a socket. It also pings it, and ends it once the session
// behind it has ended.
func (client *chatClient) write(done <-chan struct{}) {
	ticker := time.NewTicker(constants.Chat_Socket_Ping_Seconds * time.Second)
	defer ticker.Stop()
	defer client.conn.Close()

	for {
		var err error

		select {
		case <-done:
			return
		case frame := <-client.send:
			// logging out ends what the socket hears at once, not at the next ping
			if err = middleware.SessionHeld(client.encryptedUserId); err != nil {
				return
			}
			client.conn.SetWriteDeadline(time.Now().Add(chatWriteTimeout))
			err = client.conn.WriteMessage(websocket.TextMessage, frame)
		case <-ticker.C:
			if err = middleware.SessionAlive(context.Background(), client.userId, client.encryptedUserId); err == nil {
				err = client.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(chatWriteTimeout))
			}
		}

		if err != nil {
			return
		}
	}
}

func (hub *chatHub) add(client *chatClient) bool {
	hub.mu.Lock()
	defer hub.mu.Unlock()

	if len(hub.clients[client.userId]) >= constants.Chat_Socket_Per_User {
		return false
	}

	for _, id := range client.ids {
		if hub.clients[id] == nil {
			hub.clients[id] = map[*chatClient]bool{}
		}
		hub.clients[id][client] = true
	}

	return true
}

func (hub *chatHub) remove(client *chatClient) {
	hub.mu.Lock()
	defer hub.mu.Unlock()

	for _, id := range client.ids {
		delete(hub.clients[id], client)
		if len(hub.clients[id]) == 0 {
			delete(hub.clients, id)
		}
	}
}

// deliver sends an event once to each socket that hears for any of its users.
func (hub *chatHub) deliver(event redis.ChatEvent) {
	hub.mu.RLock()
	defer hub.mu.RUnlock()

	sent := map[*chatClient]bool{}
	for _, id := range event.UserIds {
		for client := range hub.clients[id] {
			if !sent[client] {
				sent[client] = true
				client.queue(event.Frame)
			}
		}
	}
}
