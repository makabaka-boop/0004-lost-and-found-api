# 失物招领信息管理服务

纯后端 API 服务，面向园区/社区的管理员与普通用户，实现「登记 → 检索 → 认领 → 审核 → 完成/关闭」的可追溯闭环。数据库为 PostgreSQL（pgx/v5），服务固定监听 `8080` 端口。

## 技术栈

- Go 1.22
- PostgreSQL（github.com/jackc/pgx/v5）+ golang.org/x/crypto

## 标准命令

```bash
go build ./...      # 编译全部包
go run ./cmd/server # 启动服务（需先提供 DATABASE_URL）
go test ./...       # 运行全部测试
go test -count=1 ./...  # 不缓存地运行全部测试
```

启动前需设置数据库连接串：

```bash
export DATABASE_URL="postgres://lostfound:lostfound@localhost:5432/lostfound?sslmode=disable"
go run ./cmd/server
```

服务启动时自动执行建表迁移，并拉起 outbox 投递与过期物品自动关闭两个后台任务。

## 环境变量

| 变量 | 说明 | 默认 |
|------|------|------|
| `ADDR` | 监听地址 | `:8080` |
| `DATABASE_URL` | PostgreSQL 连接串 | 必填 |
| `DB_MAX_CONNS` | 连接池上限 | `20` |
| `DB_MIN_CONNS` | 连接池下限 | `2` |
| `JWT_SECRET` | JWT 签名密钥 | `dev-insecure-secret-change-me` |
| `TOKEN_TTL` | JWT 有效期 | `24h` |
| `STORAGE_DIR` | 对象存储（本地）根目录 | `./data/uploads` |
| `EXPIRY_RETENTION_DAYS` | 过期物品保留天数 | `90` |
| `EXPIRY_INTERVAL` | 过期扫描间隔 | `1h` |
| `OUTBOX_INTERVAL` | outbox 投递间隔 | `5s` |
| `OUTBOX_BATCH` | outbox 单批条数 | `20` |

## 身份鉴权

两种身份来源：

1. **JWT**（推荐）：`Authorization: Bearer <token>`，通过注册/登录接口获取。
2. **请求头**（兼容旧客户端与冒烟脚本）：`X-User-Id` 与 `X-User-Role`（`USER`/`ADMIN`）。

## API 概览

统一响应包裹在 `data` 中；错误统一为 `{ "error": { "code", "message", "details" } }`。

- 鉴权：`POST /api/v1/auth/register`、`POST /api/v1/auth/login`
- 物品：`POST /api/v1/items`、`GET /api/v1/items`、`GET/PUT/DELETE /api/v1/items/{id}`、`PATCH /api/v1/items/{id}/status`、`GET /api/v1/items/{id}/logs`、`GET /api/v1/items/{id}/matches`、附件上传/列表/删除
- 认领：`POST /api/v1/items/{id}/claims`、`GET /api/v1/items/{id}/claims`、`POST /api/v1/claims/{id}/review`、`cancel`、`materials`
- 通知/统计/日志：`GET /api/v1/notifications`、`GET /api/v1/stats/items`、`GET /api/v1/logs`、`GET /api/v1/logs/export`
- 健康检查：`GET /healthz`

完整接口清单见 `README.md`。

## 状态机

物品状态：`OPEN`、`CLAIM_PENDING`、`CLAIMED`、`CLOSED`。合法流转需经认领/审核流程，非法流转返回 `409` 并写入 `result=BLOCKED` 日志。认领申请状态终态不可再变。

## 测试

```bash
go test -count=1 ./...
```

单元测试覆盖校验、枚举、状态机、健康检查、JWT、密码哈希、本地对象存储；集成测试（`internal/service`）需设置 `TEST_DATABASE_URL` 后运行，覆盖完整认领生命周期、非法流转留痕、鉴权、通知、附件、统计、匹配、撤回、补充材料与过期关闭。

冒烟脚本 `scripts/smoke_test.sh` 可真实启动服务、请求健康检查、跑通创建→检索→认领→审核→状态日志→非法流转拦截的完整链路（自动管理临时数据库与进程清理）。

## 目录结构

```
cmd/server/            入口与装配、后台任务启动
internal/config/       环境配置
internal/errs/         错误类型与 HTTP 映射
internal/auth/         JWT 签发校验、密码哈希
internal/model/        领域实体、枚举与校验
internal/postgres/     连接与迁移
internal/repository/   数据访问
internal/service/      业务规则与状态机
internal/httpapi/      路由、处理器与中间件
internal/storage/      对象存储抽象（本地实现）
internal/outbox/       outbox 后台投递 worker
internal/worker/       过期物品自动关闭后台任务
scripts/smoke_test.sh  冒烟脚本
```

## 打包镜像（评测用）

使用 `benzhi.Dockerfile`（单阶段 `golang:1.22`，保留完整 Go 工具链，构建时预下载依赖并执行 `go build ./...`，启动后进入 bash）：

```bash
chmod +x build_benzhi_docker.sh
./build_benzhi_docker.sh my-go-task linux/arm64   # 或 linux/amd64
docker run -it my-go-task:latest
```
