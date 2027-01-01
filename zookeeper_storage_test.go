package zookeeper_storage

import (
	"context"
	storage_test_helper "github.com/storage-lock/go-storage-test-helper"
	"github.com/stretchr/testify/assert"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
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
	// 让容器输出落到 os.Stderr（和进程同一条流），go test 会把 os.Exit 之前的
	// 缓冲一股脑丢掉；不接 Stdout/Stderr 时 docker 侧的失败原因根本看不到。
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		// 无法启动 ZooKeeper，跳过测试
		os.Exit(0)
	}

	zkCleanup = func() {
		cmd.Process.Kill()
		cmd.Wait()
		exec.Command("docker", "rm", "-f", "zookeeper-storage-test").Run()
	}

	// 等待 ZooKeeper 就绪：用 4lw 的 ruok 命令轮询，而不是只看端口是否 listen。
	// 容器端口在 ZK 进入 serving 之前就已经 listen，此时连上去会被 reset
	// （表现为 "authentication failed: EOF"），必须等 ZK 自己回 imok 才算可用。
	if !waitZooKeeperReady("127.0.0.1:"+port, 90*time.Second) {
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

// waitZooKeeperReady 用 ZooKeeper 的 4lw 命令 srvr 轮询，直到实例返回 Mode 或超时。
// 只判断 TCP 可连是不够的：容器端口在 ZK serve 之前就已 listen，此时连接会被
// reset，后面的用例会拿到一个立刻失效的会话。
func waitZooKeeperReady(addr string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if zkServing(addr) {
			return true
		}
		time.Sleep(500 * time.Millisecond)
	}
	return false
}

// zkServing 发一条 srvr，响应里带 "Mode: " 说明实例已在对外服务。
// 之前一条是 "This ZooKeeper instance is not currently serving requests"，
// 端口 listen 但还没 serve 的窗口里客户端连上去会被 reset。
func zkServing(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte("srvr")); err != nil {
		return false
	}
	resp, err := io.ReadAll(io.LimitReader(conn, 4096))
	if err != nil {
		return false
	}
	return strings.Contains(string(resp), "Mode: ")
}
