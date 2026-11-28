# 四川麻将 Web 后端

单进程多桌的四川麻将后端。本期打通机械玩法：108 张牌墙、洗牌发牌、定缺、摸打轮转、超时兜底、荒庄结束、自动开下一手，以及注册登录、开桌入座、stint（在座记录）记账和 3 只系统机器人。

碰/杠/胡判定、番型与输赢结算、机器人决策引擎按接口预留，下期实现；当前规则校验放行、荒庄为空结算，protocol 已预留相关命令、事件与 DTO。

## 架构

- **Manager**（`src/service/table/manager.go`）：单进程内的多桌注册表，维护 `rooms`、一人一桌的 `userIndex` 预留、`max_tables` 上限、收桌后 60 秒墓碑；按 `table_id` 路由命令与视图。
- **Actor**（`src/service/table/actor.go`）：每桌一个串行 goroutine，独占该桌运行时状态；命令、视图、内部定时事件都通过 channel 进入，无锁并发。
- **事件总线 + Projector**：每桌独立事件日志（seq 单调、容量 4096）；`TilesDealt`、`TileDrawn` 为私有事件，投影器按 viewer 过滤，其他玩家只能看到手牌张数。
- **命令幂等**：每个用户每桌独立命令序号。相同 seq 重放上次结果，更小的 seq 返回 `StaleSequence`；失败的命令同样消费 seq；离座后序号重置，重新入座从 1 开始。
- **手牌流程**（`src/service/hand/`）：`Waiting → Dingque → Playing → Ended`；出牌后再判断牌墙是否为空，保证最后一张摸到的牌可以打出；守恒 `墙 + 手牌 + 弃牌 == 108`。
- **座位生命周期**：手内离座转 `PendingLeave`，由计时器加速代打，本手结束后释放；断线超过宽限走同一路径；host 离开自动转移；最后一名真人离开自动收桌。
- **规则/机器人留空**：`src/domain/rule` 的 `Engine` 目前全部放行/空结算；`src/service/bot` 的 `Decider` 永远返回未实现，Actor 收到失败决策后走机械兜底（定缺选最少花色、出牌优先缺门/刚摸的牌）。

## 目录

```
main.go                    启动参数与信号处理
mod/server/                模块装配、HTTP 路由、启动对账
deploy/schema.sql          MySQL 建表
src/
  constant/                座位/牌墙/花色/命令与事件枚举
  config/                  data/config.json 加载与默认值
  domain/entity|value|rule 领域实体、视图与错误、规则接口
  manager/eventbus|dal     事件总线、MySQL 仓储/事务、机器人档案
  kit/                     状态码、日志、密码、限流、文件工具
  protocol/httpapi         HTTP DTO
  converter/               领域 ↔ HTTP 转换
  handler/                 HTTP handler、鉴权、限流
  service/auth             进程内会话
  service/login            注册/登录/登出/账本
  service/table            多桌 Manager、每桌 Actor、投影器
  service/hand             机械麻将流程
  service/bot              机器人决策接口与 stub
```

## 运行

依赖 Go 1.22 与 MySQL 8.0。

```bash
mysql -h 127.0.0.1 -u root -p < deploy/schema.sql
export MAHJONG_MYSQL_DSN='root:pass@tcp(127.0.0.1:3306)/mahjong?parseTime=true'
go run -buildvcs=false . -addr :8080 -invite-code dev
```

| 参数 | 环境变量 | 说明 |
|---|---|---|
| `-addr` | — | HTTP 监听地址，默认 `:8080` |
| `-data-dir` | — | 配置目录，默认 `data`，首次启动生成 `config.json` |
| `-mysql-dsn` | `MAHJONG_MYSQL_DSN` | 必填，数据库连接串 |
| `-invite-code` | `MAHJONG_INVITE_CODE` | 非空时注册必须携带邀请码 |
| `-trust-proxy` | — | 信任 `X-Forwarded-For` / `X-Real-IP`，用于登录限流与日志 |
| `-max-tables` | — | 同时存在的牌桌上限，默认 100 |

`data/config.json` 每桌开桌时重新读取，修改后对下一桌生效：

```json
{
  "action_timeout_seconds": 15,
  "dingque_timeout_seconds": 15,
  "auto_start_delay_seconds": 3,
  "disconnect_leave_seconds": 120,
  "pending_leave_action_delay_seconds": 1,
  "disconnect_scan_interval_seconds": 10,
  "enable_bots": true
}
```

## HTTP 协议

所有响应统一为 `{code, message, data, server_time}`。`code=0` 成功；`10001` 参数错误、`10002` 无权限、`10005` 未登录、`10007` 限流、`99999` 内部错误；`20004` 起为牌桌业务拒绝，HTTP 状态仍为 200（401/429/500 仅用于鉴权、限流、内部错误）。

鉴权：`Authorization: Bearer <token>` 或 `X-Token: <token>`。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/healthz` | 健康检查（含 MySQL Ping） |
| POST | `/register` | `{nickname,password,invite_code}` → `{user_id,token,view}` |
| POST | `/login` | `{account,password}` → `{user_id,token,view}` |
| POST | `/logout` | 使当前 token 失效 |
| POST | `/tables` | `{bot_count 0..3}`，开桌并让本人坐 0 号位 |
| GET | `/tables` | 牌桌摘要列表 |
| POST | `/commands` | 牌桌命令，见下 |
| GET | `/view?tableId=&sinceSeq=` | 当前/指定牌桌视图与增量事件 |
| GET | `/ledger` | 本人金币与 stint 记录 |

命令通用字段：`table_id`、`seq`、`kind`，按 kind 追加字段。`kind`：1 入座（`seat_index` 可选）、2 离座、3 开手（host）、4 定缺（`hand_id`,`dingque_suit`）、5 出牌（`hand_id`,`tile{suit,rank}`,`view_seq`）、6 收桌（host）、7 添加机器人（`bot_id`）、8 移除机器人（`seat_index`）、9 碰/杠/胡预留（返回 `ActionNotAllowed`）、10 过牌预留。

`view_seq` 仅在出牌时校验：客户端必须基于最近一次收到的 `view.seq` 发命令。视图返回 `next_command_seq`，客户端应使用该值作为下一条命令的 `seq`。

事件 kind：1 `TableCreated`、2 `PlayerSeated`、3 `PlayerPendingLeave`、4 `PlayerLeft`、5 `TableEnded`、6 `HostChanged`；20 `HandStarted`、21 `TilesDealt`（私有）、22 `DingqueChosen`、23 `DingquePhaseEnded`、24 `TileDrawn`（私有）、25 `TileDiscarded`、26 `TurnStarted`、27 `HandEnded`、28 `HandSettled`；29–32 为碰杠胡预留。私有事件对其他人不可见，事件 seq 允许出现空洞。

## 持久化

- `users`、`player_resources`、`stints`、`system_bots` 四张表，全部 InnoDB/utf8mb4；时间与 ID 为 `BIGINT UNSIGNED`，无 JSON/TINYINT 列。
- 房间、座位、手牌、事件只存在于内存；服务重启后牌桌消失。
- 本期 stint 的 `entry` 与 `exit_resources` 均为 0（金币增减随下期结算实现）。
- 启动时把所有 `end_time=0` 的 stint 以 `exit_resources=entry` 中性关闭，崩溃窗口不会造成资源变动。
- `GET_LOCK('mahjong-server:<db>')` 保证同一数据库只跑一个进程；**不支持多实例部署**。
- 会话 token 只存进程内（24h TTL），重启后需重新登录。

## 测试

```bash
go test ./... -count=1
go test ./... -race -count=1
```

测试仅使用标准库 `testing` 与手写 fake，不引入 mock 框架；牌墙、手牌、Actor、Manager、投影、登录与 HTTP 层均为纯内存测试，不依赖 MySQL。MySQL 冒烟测试需先建库并配置 `MAHJONG_MYSQL_DSN`。
