package server

import (
	"database/sql"
	"log/slog"

	"github.com/saasuke-labs/kotomi/pkg/auth"
	"github.com/saasuke-labs/kotomi/pkg/db"
	"github.com/saasuke-labs/kotomi/pkg/moderation"
	"github.com/saasuke-labs/kotomi/pkg/notifications"
	views "github.com/saasuke-labs/kotomi/pkg/templates"
)

// Config holds the configuration for creating a Server
type Config struct {
	CommentStore          db.Store
	DB                    *sql.DB
	Templates             views.Executor
	Auth0Config           *auth.Auth0Config
	Moderator             moderation.Moderator
	ModerationConfigStore *moderation.ConfigStore
	NotificationQueue     *notifications.Queue
	Logger                *slog.Logger
}
