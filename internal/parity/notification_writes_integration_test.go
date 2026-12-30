//go:build integration

package parity

import (
	"context"
	"crypto/rand"
	"fmt"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/notifications"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestNotificationDeviceAndReadWritesMatchMonolith(t *testing.T) {
	ctx := context.Background()
	monolithDB := qDOpenPool(t, ctx, requiredQDErrorEnv(t, "PARITY_DATABASE_URL"))
	goDB := qDOpenPool(t, ctx, requiredQDErrorEnv(t, "PARITY_WRITE_DATABASE_URL"))
	goAdmin := qDOpenPool(t, ctx, requiredQDErrorEnv(t, "PARITY_WRITE_ADMIN_DATABASE_URL"))
	ids := []string{qDNewUUID(t), qDNewUUID(t)}
	token := "q-d-device-" + ids[0]
	userIDs := []string{qDUserID(t, ctx, monolithDB), qDUserID(t, ctx, goAdmin)}
	if userIDs[0] != userIDs[1] {
		t.Fatalf("parity-owner ids differ: monolith=%s Go=%s", userIDs[0], userIDs[1])
	}
	seedQDNotification(t, ctx, monolithDB, ids[1], userIDs[0])
	seedQDNotification(t, ctx, goAdmin, ids[1], userIDs[1])
	t.Cleanup(func() {
		cleanupQDNotification(t, ctx, monolithDB, ids[1], token)
		cleanupQDNotification(t, ctx, goAdmin, ids[1], token)
	})
	resolveUser := func(ctx context.Context, subject string, operation authz.ReadOperation) (string, error) {
		return authz.ResolveUserID(ctx, goDB, subject, operation)
	}
	handler := notifications.NewHandler(notifications.NewService(notifications.NewRepository(goDB), resolveUser), nil)
	assertQDEndpointParity(t, handler, "POST", "/api/v1/notifications/devices", "POST /api/v1/notifications/devices", "",
		`{"token":"`+token+`","platform":"WEB"}`, "parity-owner", nil, nil)
	assertNotificationDeviceCount(t, ctx, monolithDB, token, 1)
	assertNotificationDeviceCount(t, ctx, goAdmin, token, 1)
	assertQDEndpointParity(t, handler, "PATCH", "/api/v1/notifications/"+ids[1]+"/read", "PATCH /api/v1/notifications/{id}/read", "", "", "parity-owner", map[string]string{"id": ids[1]}, nil)
	assertNotificationRead(t, ctx, monolithDB, ids[1], true)
	assertNotificationRead(t, ctx, goAdmin, ids[1], true)
	assertQDEndpointParity(t, handler, "DELETE", "/api/v1/notifications/devices", "DELETE /api/v1/notifications/devices", "token="+token, "", "parity-owner", nil, nil)
	assertNotificationDeviceCount(t, ctx, monolithDB, token, 0)
	assertNotificationDeviceCount(t, ctx, goAdmin, token, 0)
}

func qDNewUUID(t *testing.T) string {
	t.Helper()
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		t.Fatal(err)
	}
	bytes[6] = bytes[6]&0x0f | 0x40
	bytes[8] = bytes[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", bytes[0:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:16])
}

func qDUserID(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var userID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM users WHERE cognito_sub='parity-owner'`).Scan(&userID); err != nil {
		t.Fatalf("find parity-owner user: %v", err)
	}
	return userID
}

func seedQDNotification(t *testing.T, ctx context.Context, pool *pgxpool.Pool, notificationID, userID string) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO notifications(id,user_id,type,title,message,reference_id,"read",created_at)
VALUES($1::uuid,$2::uuid,'WALLET_INVITATION','Q-D test','isolated read-state test',NULL,false,now())`, notificationID, userID); err != nil {
		t.Fatalf("insert Q-D notification fixture: %v", err)
	}
}

func cleanupQDNotification(t *testing.T, ctx context.Context, pool *pgxpool.Pool, notificationID, token string) {
	t.Helper()
	if _, err := pool.Exec(ctx, `DELETE FROM notification_device_tokens WHERE token=$1`, token); err != nil {
		t.Errorf("remove Q-D device fixture: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM notifications WHERE id=$1::uuid`, notificationID); err != nil {
		t.Errorf("remove Q-D notification fixture: %v", err)
	}
}

func assertNotificationDeviceCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, token string, expected int) {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM notification_device_tokens WHERE token=$1`, token).Scan(&count); err != nil || count != expected {
		t.Fatalf("notification device count=%d want=%d err=%v", count, expected, err)
	}
}

func assertNotificationRead(t *testing.T, ctx context.Context, pool *pgxpool.Pool, notificationID string, expected bool) {
	t.Helper()
	var read bool
	if err := pool.QueryRow(ctx, `SELECT "read" FROM notifications WHERE id=$1::uuid`, notificationID).Scan(&read); err != nil || read != expected {
		t.Fatalf("notification read=%t want=%t err=%v", read, expected, err)
	}
}
