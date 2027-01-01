package zookeeper_storage

import (
	"context"
	"os"
	"testing"

	"github.com/storage-lock/go-storage"
	"github.com/stretchr/testify/assert"
)

// TestZookeeperStorageHealth 验证 HealthCheckable：根路径存在的会话健康返回 nil，
// Close 之后（client 置 nil）必须报错，零值不得 panic。
func TestZookeeperStorageHealth(t *testing.T) {
	hosts := os.Getenv("STORAGE_LOCK_ZOOKEEPER_HOSTS")
	if hosts == "" {
		t.Skip("STORAGE_LOCK_ZOOKEEPER_HOSTS not set and ZooKeeper not available")
	}
	ctx := context.Background()

	s, err := NewZookeeperStorage(ctx, &ZookeeperStorageOptions{
		ConnectionManager: NewZookeeperConnectionManagerFromHosts([]string{hosts}),
		KeyPrefix:         "health_probe",
	})
	// 环境不具备（TestMain 里临时容器没起来）就跳过：集成测试不该让 CI 变红。
	if err != nil {
		t.Skipf("ZooKeeper at %s 不可用，跳过：%v", hosts, err)
	}

	var health storage.HealthCheckable = s
	assert.Nil(t, health.Health(ctx))

	// 取消的 ctx 直接返回，不发请求。
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	assert.NotNil(t, health.Health(canceled))

	// Close 把 client 置 nil：此后再探活必须报错，
	// 否则 /health 会把已经关掉连接的实例报成健康。
	assert.Nil(t, s.Close(ctx))
	assert.NotNil(t, health.Health(ctx))

	// 零值（未 Init）也不得 panic。
	var zero ZookeeperStorage
	assert.NotNil(t, zero.Health(ctx))
}
