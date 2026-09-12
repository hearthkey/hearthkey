package audit

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

func TestLogSink(t *testing.T) {
	var buf bytes.Buffer
	sink := NewLogSink(slog.New(slog.NewTextHandler(&buf, nil)))
	id := uuid.New()
	sink.Record(context.Background(), Event{
		Action: SecretUpdated, Actor: model.Principal{Type: model.PrincipalUser, ID: id},
		ActorName: "Admin", Key: "jellyfin/DB_PASSWORD", Version: 2, At: time.Now(),
	})
	line := buf.String()
	for _, want := range []string{"msg=audit", "action=secret.updated", "actor_type=user", "actor_id=" + id.String(), "actor=Admin", "key=jellyfin/DB_PASSWORD", "version=2"} {
		if !strings.Contains(line, want) {
			t.Errorf("missing %q in %q", want, line)
		}
	}

	buf.Reset()
	sink.Record(context.Background(), Event{Action: SecretDeleted, Key: "k"})
	if strings.Contains(buf.String(), "version=") {
		t.Errorf("version logged for a delete: %q", buf.String())
	}
}
