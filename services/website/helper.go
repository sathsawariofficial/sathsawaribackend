package website

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"

	"rideshare/pkgs/database"
	"rideshare/pkgs/database/redis"

	"github.com/gin-gonic/gin"
)

// call runs an API handler for the current request and hands back what it answered.
// The handler gets a request of its own without the visitor's headers, so it always
// sees an anonymous caller.
func call(ctx *gin.Context, handler gin.HandlerFunc, method string, query url.Values, body []byte) (status int, code int, data json.RawMessage, err error) {
	recorder := httptest.NewRecorder()
	inner, _ := gin.CreateTestContext(recorder)

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}

	inner.Request, err = http.NewRequestWithContext(ctx.Request.Context(), method, "/?"+query.Encode(), reader)
	if err != nil {
		return
	}
	if body != nil {
		inner.Request.Header.Set("Content-Type", "application/json")
	}

	handler(inner)

	var response struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err = json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		return
	}

	return recorder.Code, response.Code, response.Data, nil
}

// claimContact takes the sender's one message for the hour. It is taken before the
// message is saved, so that two requests arriving together cannot both get through,
// and release gives it back when the message was not saved after all.
func claimContact(ip, number string) (release func(), allowed bool, err error) {
	rdb := database.DatabaseConn.RedisConn
	var taken []string
	release = func() {
		for _, key := range taken {
			// a key that cannot be removed simply runs out with the hour
			_ = redis.DeleteRedisValue(rdb, key)
		}
	}

	for _, key := range []string{contactKeyPrefix + "ip:" + ip, contactKeyPrefix + "number:" + number} {
		allowed, err = redis.SetIfAbsent(rdb, key, "1", contactWindow)
		if err != nil || !allowed {
			release()
			return
		}
		taken = append(taken, key)
	}
	return
}
