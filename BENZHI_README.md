# BENZHI_README

## 项目说明

- 项目：zhanglei10281852-gif/gogo-98
- 项目用途：Cutlass is a small command line toolkit for delimited text: it cuts fields, sorts records by several keys at once, drops duplicates, matches glob patterns, chains all of that into a pipeline, and lays text out for a terminal. It is written in Go with the standard library only, builds offline, and runs as a single static binary.
- Go 工具链：`golang:1.22`
- 前端工具链：无

## 标准构建、运行和测试命令

进入容器后执行：

```bash
# 编译
cd '/app' && GOTOOLCHAIN=local go build ./...

# 启动
cd '/app' && GOTOOLCHAIN=local go run ./cmd/cutlass

# 测试
cd '/app' && GOTOOLCHAIN=local go test ./...
```

## Docker 构建和进入容器

```bash
chmod +x build_benzhi_docker.sh
./build_benzhi_docker.sh benzhi-task-98-amd64 linux/amd64
./build_benzhi_docker.sh benzhi-task-98-arm64 linux/arm64
docker run -it benzhi-task-98-amd64:latest
docker run -it --platform linux/arm64 benzhi-task-98-arm64:latest
```

## 题目验证命令

1. 预期退出码 0：`go test ./internal/sortkey -run "^TestReverseModifierOrdersOneKeyDownwards$" -count=1 -v`
2. 预期退出码 0：`go test -buildvcs=false -count=1 ./...`
3. 预期退出码 0：`go build ./... && go vet ./...`

## Bug 复现

Bug 现象、触发步骤和完整错误信息见 `BUG_REPRO.md`。
