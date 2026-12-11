package ports

import (
	"context"
	"errors"
)

// ErrLidarrCommandGone means the command id is not on Lidarr anymore.
var ErrLidarrCommandGone = errors.New("lidarr command is gone")

type LidarrClient interface {
	Ping(ctx context.Context) error
	RequestImport(ctx context.Context, albumPath string) error
}
