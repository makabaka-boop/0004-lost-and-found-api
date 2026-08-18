# 失物招领信息管理服务

纯后端 API 失物招领服务，面向园区/社区的管理员与普通用户，实现「登记 → 检索 → 认领 → 审核 → 完成/关闭」的可追溯闭环。

## 技术栈

- Go 1.22
- PostgreSQL（pgx/v5 驱动）
- 固定监听端口 `8080`

## 快速开始

### 本地运行（需 PostgreSQL）

```bash
export DATABASE_URL="postgres://lostfound:lostfound@localhost:5432/lostfound?sslmode=disable"
go run ./cmd/server
```

服务启动时自动执行建表迁移。

### Docker Compose

```bash
docker compose up --build
```

### 冒烟测试

```bash
export TEST_DATABASE_URL="postgres://lostfound:lostfound@localhost:5432/lostfound?sslmode=disable"
bash scripts/smoke_test.sh
```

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

服务支持两种身份来源：

1. **JWT**（推荐）：`Authorization: Bearer <token>`，通过注册/登录接口获取。
2. **请求头**（兼容旧客户端与冒烟脚本）：`X-User-Id` 与 `X-User-Role`（`USER`/`ADMIN`）。

## API

统一响应包裹在 `data` 中；错误统一为 `{ "error": { "code", "message", "details" } }`。

### 鉴权

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/v1/auth/register` | 注册（返回 JWT） |
| POST | `/api/v1/auth/login` | 登录（返回 JWT） |

### 物品

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/v1/items` | 创建招领/寻物记录 |
| GET | `/api/v1/items` | 组合检索（keyword/category/location/type/status/time_from/time_to/page/page_size） |
| GET | `/api/v1/items/{id}` | 查看详情 |
| PUT | `/api/v1/items/{id}` | 更新业务字段（发布者或管理员，终态不可改） |
| DELETE | `/api/v1/items/{id}` | 软关闭（转 CLOSED 并留痕） |
| PATCH | `/api/v1/items/{id}/status` | 手动变更状态（target_status/reason） |
| GET | `/api/v1/items/{id}/logs` | 查询该物品状态变更日志 |
| GET | `/api/v1/items/{id}/matches` | 按分类/地点匹配相反类型物品建议 |
| GET | `/api/v1/items/{id}/attachments` | 列出图片附件 |
| POST | `/api/v1/items/{id}/attachments` | 上传图片附件（multipart `file`） |
| DELETE | `/api/v1/items/{id}/attachments/{aid}` | 删除附件 |

### 认领

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/v1/items/{id}/claims` | 提交认领申请 |
| GET | `/api/v1/items/{id}/claims` | 列出认领申请（管理员） |
| POST | `/api/v1/claims/{id}/review` | 审核（action=APPROVE/REJECT） |
| POST | `/api/v1/claims/{id}/cancel` | 申请人撤回待审申请 |
| POST | `/api/v1/claims/{id}/materials` | 补充材料 |
| GET | `/api/v1/claims/{id}/materials` | 列出补充材料 |

### 通知 / 统计 / 日志

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/v1/notifications` | 列出我的站内通知（支持 `unread=true` 与分页） |
| POST | `/api/v1/notifications/{id}/read` | 标记通知已读 |
| GET | `/api/v1/stats/items` | 分类/状态/类型/时间段统计（管理员） |
| GET | `/api/v1/logs` | 全局日志检索（管理员，多条件 + 分页） |
| GET | `/api/v1/logs/export` | 日志 CSV 导出（管理员） |

### 健康检查

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/healthz` | 健康检查，返回服务与数据库连接状态 |

## 状态机

物品状态：`OPEN`、`CLAIM_PENDING`、`CLAIMED`、`CLOSED`。

合法流转：

- `OPEN -> CLAIM_PENDING`（提交认领）
- `OPEN -> CLOSED`（手动关闭）
- `CLAIM_PENDING -> CLAIMED`（审核通过）
- `CLAIM_PENDING -> OPEN`（审核驳回/申请人撤回）
- `CLAIM_PENDING -> CLOSED`（手动关闭并驳回待审）
- `CLOSED -> OPEN`（重新开放）

非法流转返回 `409` 并写入 `result=BLOCKED` 日志。

认领申请状态：`PENDING -> APPROVED / REJECTED / CANCELLED`，终态不可再变。

## 变更留存与后台任务

- 所有物品状态变更、认领审核、撤回均在同一事务内写入 `status_change_logs`，合法写 `SUCCESS`，非法尝试写 `BLOCKED`。
- 站内通知写入 `notifications`，同时将事件写入 `outbox_messages`，由后台 `outbox` worker 投递（当前为日志送达）。
- 后台 `expiry` 任务定期将超过保留期限的 OPEN/CLAIM_PENDING 物品自动关闭。

## 测试

```bash
go test -count=1 ./...
```

- 单元测试覆盖校验、枚举、状态机、健康检查、JWT、密码哈希、本地对象存储。
- 集成测试（`internal/service`）需设置 `TEST_DATABASE_URL` 后运行，覆盖完整认领生命周期、非法流转留痕、鉴权、通知、附件、统计、匹配、撤回、补充材料与过期关闭。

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
