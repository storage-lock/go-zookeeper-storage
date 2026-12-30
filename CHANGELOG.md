# Changelog

## v0.1.3
_发布日期：2026-12-30_

- build: 依赖对齐到 go-storage v0.2.0 / go-storage-lock v0.3.8

## v0.1.2
_发布日期：2026-12-30_


### 修复

- 测试不再因为 ZooKeeper 容器启动慢而 panic：`TestMain` 用端口轮询替代固定 15s sleep，
  连不上就整体跳过；`TestZookeeperStorage` 在构造失败时 `Skipf` 而不是继续用 nil Storage
  （此前会 `panic: invalid memory address or nil pointer dereference`）。语义套件本身未改。

## v0.1.1
_发布日期：2026-12-30_

- chore: 补 MIT LICENSE


## v0.0.2
_发布日期：2026-10-24_

- build: require published go-events v0.0.5

## v0.0.1
_发布日期：2026-10-12_

- build: 依赖改为已发布版本，移除本地 replace
