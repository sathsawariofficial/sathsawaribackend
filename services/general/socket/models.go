package socket

import (
	"rideshare/pkgs/utils"
	"sync"

	"github.com/gorilla/websocket"
)

type StatsRequestWrapper struct {
	Type  string `json:"type"`
	Token string `json:"token"`
}

type LocationSearchRequest struct {
	DeviceId string  `json:"device_id"`
	Place    string  `json:"place"`
	UserLat  float64 `json:"lat"`
	UserLng  float64 `json:"long"`
}

type LocationSearchResponse struct {
	Locations []utils.Location `json:"locations"`
}

// ChatRequestFrame is what a client sends down the chat socket. Auth comes first with
// the sessionId of a login, anything after it needs none.
type ChatRequestFrame struct {
	Type  string `json:"type"`
	Token string `json:"token"`
}

// chatClient is one open chat socket.
type chatClient struct {
	conn *websocket.Conn
	send chan []byte
	// the user signed in on it, and the ids it is told about: theirs and their sub
	// accounts'
	userId          string
	encryptedUserId string
	ids             []string
}

// chatHub is the sockets open on this server, by the ids they hear for.
type chatHub struct {
	mu      sync.RWMutex
	clients map[string]map[*chatClient]bool
}
