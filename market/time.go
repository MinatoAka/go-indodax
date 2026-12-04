package market

import (
	"context"
	"encoding/json"
	"time"
)

// serverTimeResponse adalah bentuk respons /api/server_time.
type serverTimeResponse struct {
	Timezone   string `json:"timezone"`
	ServerTime int64  `json:"server_time"`
}

// ServerTime mengambil jam server Indodax dalam UTC.
func (c *Client) ServerTime(ctx context.Context) (time.Time, error) {
	body, err := c.get(ctx, serverTimePath, nil)
	if err != nil {
		return time.Time{}, err
	}

	var raw serverTimeResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return time.Time{}, err
	}

	var sec, nsec int64
	if raw.ServerTime > 1_000_000_000_000 {
		sec = raw.ServerTime / 1000
		nsec = (raw.ServerTime % 1000) * int64(time.Millisecond)
	} else {
		sec = raw.ServerTime
	}

	return time.Unix(sec, nsec).UTC(), nil
}

// ServerTimeString mengambil jam server dalam format "2006/01/02 15:04:05 UTC".
func (c *Client) ServerTimeString(ctx context.Context) (string, error) {
	t, err := c.ServerTime(ctx)
	if err != nil {
		return "", err
	}
	return t.Format("2006/01/02 15:04:05 UTC"), nil
}
