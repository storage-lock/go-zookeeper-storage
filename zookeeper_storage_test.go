package zookeeper_storage

import (
	"context"
	storage_test_helper "github.com/storage-lock/go-storage-test-helper"
	"github.com/stretchr/testify/assert"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"
)

var zkCleanup func()

func TestMain(m *testing.M) {
	envName := "STORAGE_LOCK_ZOOKEEPER_HOSTS"
	hosts := os.Getenv(envName)
	if hosts != "" {
		zkCleanup = func() {}
		os.Exit(m.Run())
	}

	// 尝试使用 Docker 启动临时 ZooKeeper
	port := "12181"
	cmd := exec.Command("docker", "run", "--rm",
		"-p", port+":2181",
		"-e", "ZOOKEEPER_CLIENT_PORT=2181",
		"--name", "zookeeper-storage-test",
		"confluentinc/cp-zookeeper:7.4.0",
	)
	if err := cmd.Start(); err != nil {
		// 无法启动 ZooKeeper，跳过测试
		os.Exit(0)
	}

	zkCleanup = func() {
		cmd.Process.Kill()
		cmd.Wait()
		exec.Command("docker", "rm", "-f", "zookeeper-storage-test").Run()
	}

	// 等待 ZooKeeper 就绪：轮询端口而不是固定 sleep，
	// 固定 sleep 在容器冷启动慢于 15s 时会让后续用例拿到连不上的连接并 panic。
	if !waitPort("127.0.0.1:"+port, 60*time.Second) {
		zkCleanup()
		os.Setenv(envName, "")
		os.Exit(0) // 没起来就整体跳过，不把「环境不可用」算成语义失败
	}
	os.Setenv(envName, "localhost:"+port)
	exitCode := m.Run()

	zkCleanup()
	os.Exit(exitCode)
}

func TestZookeeperStorage(t *testing.T) {
	envName := "STORAGE_LOCK_ZOOKEEPER_HOSTS"
	hosts := os.Getenv(envName)
	if hosts == "" {
		t.Skip("STORAGE_LOCK_ZOOKEEPER_HOSTS not set and ZooKeeper not available")
	}

	connectionManager := NewZookeeperConnectionManagerFromHosts([]string{hosts})
	s, err := NewZookeeperStorage(context.Background(), &ZookeeperStorageOptions{
		ConnectionManager: connectionManager,
		KeyPrefix:         storage_test_helper.TestTableName,
	})
	if !assert.NoError(t, err) || s == nil {
		t.Skipf("ZooKeeper at %s 不可用，跳过：%v", hosts, err)
	}
	storage_test_helper.TestStorage(t, s)
}

// waitPort 轮询到端口可连或超时，代替固定 sleep。
func waitPort(addr string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			_ = conn.Close()
			return true
		}
		time.Sleep(500 * time.Millisecond)
	}
	return false
}
