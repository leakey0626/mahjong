# 四川麻将 Web 后端

单进程多桌的四川麻将后端。本期实现四川麻将血战到底完整规则：108 张牌墙、定缺、摸打轮转、碰/杠/胡、一炮多响、抢杠、刮风下雨、门前清/断幺九/根、番型与每手结算、荒庄查大叫/查花猪，以及注册登录、开桌入座、stint（在座记录）记账和 3 只系统机器人。

每手结束后真人的分数立即落库（可正可负），机器人分数只留在内存视图、不写任何系统账户。机器人决策仍是 stub：只机械定缺/出牌，鸣牌窗口一律过牌，自己回合不主动自摸/杠；策略/引擎留待下期。

## 架构

- **Manager**（`src/service/table/manager.go`）：单进程内的多桌注册表，维护 `rooms`、一人一桌的 `userIndex` 预留、`max_tables` 上限、收桌后 60 秒墓碑；按 `table_id` 路由命令与视图。
- **Actor**（`src/service/table/actor.go`）：每桌一个串行 goroutine，独占该桌运行时状态；命令、视图、内部定时事件都通过 channel 进入，无锁并发。
- **事件总线 + Projector**：每桌独立事件日志（seq 单调、容量 4096）；`TilesDealt`、`TileDrawn` 为私有事件，投影器按 viewer 过滤，其他玩家只能看到手牌张数。
- **命令幂等**：每个用户每桌独立命令序号。相同 seq 重放上次结果，更小的 seq 返回 `StaleSequence`；失败的命令同样消费 seq；离座后序号重置，重新入座从 1 开始。
- **手牌流程**（`src/service/hand/`）：`Waiting → Dingque → Playing → Claiming → Ended`；出牌后先开碰/杠/胡窗口，窗口解决后再摸牌或荒庄，保证最后一张摸到的牌可以打出；守恒 `墙 + 手牌 + 副露 + 弃牌 + 胡牌张 == 108`。
- **座位生命周期**：手内离座转 `PendingLeave`，由计时器加速代打，本手结束后释放；断线超过宽限走同一路径；host 离开自动转移；最后一名真人离开自动收桌。
- **规则引擎**：`src/domain/rule` 的 `Sichuan` 无状态实现完整血战规则，生产由 `mod/server` 注入；`Stub` 保留作为测试默认。
- **机器人**：`src/service/bot` 的 `Decider` 仍是 stub；Actor 收到失败决策后走机械兜底（定缺选最少花色、出牌优先缺门/刚摸的牌），鸣牌窗口自动过牌。

## 四川规则与计分

- 4 人血战到底，108 张（万/条/筒，无字牌）；定缺后必须先打完缺门牌，不能吃。
- 胡牌后退出后续摸打与赔付；3 人胡或牌墙摸完结束本手。一炮多响时同一张弃牌所有可胡者都胡，点炮者分别支付；抢杠胡同样可多家。已胡玩家不再支付杠分与胡分。
- 鸣牌优先级：胡 > 杠 > 碰。杠需要补牌，牌墙为空时不能杠；暗杠不可抢，补杠可被抢杠胡。
- 刮风下雨即时入账：直杠由放杠者付 2×底分，补杠每个未胡玩家付 1×，暗杠每个未胡玩家付 2×。
- 荒庄只结算未胡玩家：花猪赔每个非花猪未胡玩家 16×底分且不再参与查大叫；非花猪未听牌者赔每个听牌者其最大可能番；不退税。第 3 家胡牌立即结束，不做查叫；收桌只汇总已发生的杠/胡账本。
- 底分 1，不封顶；最终结算零和，玩家本手分数可正可负，每手结束后立即落库。

牌型取最大，再加番：

| 牌型 | 番 |
|---|---|
| 平胡 | 1 |
| 对对胡 | 2 |
| 七对 / 清一色 | 3 |
| 清对（清一色+对对胡） | 4 |
| 龙七对 / 清七对 | 5 |
| 清龙七对 | 6 |

加番各 +1、可叠加：门清（无明副露，暗杠不影响）、断幺九、自摸、杠上花、杠上炮、抢杠胡、金钩钓（4 个明副露单钓将，与门清互斥；暗杠不算明副露）、海底捞月（仅自摸最后一张）、每个“根”（四张同牌，含杠；龙七对/清龙七对吸收首根，后续根才 +1）。

倍数 = `2^(总番-1)`，1 番=1 倍、2 番=2 倍，不封顶。本期定死的边界：七对不能带暗杠；绝张也算听（候选牌已持有 4 张则跳过）；海底只认自摸；结束原因优先级 3 胡 > 牌墙空 > 收桌。

## 目录

```
main.go                    启动参数与信号处理
mod/server/                模块装配、HTTP 路由、启动对账
deploy/schema.sql          MySQL 建表
docs/protocol.md           前后端 HTTP 协议（信封、错误码、命令、轮询、结算）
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
  service/hand             手牌流程、鸣牌窗口与结算接线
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

前后端交互与 tex 一致：纯 HTTP 短轮询，无 WebSocket。所有响应统一为 `{base_resp:{code,message}, view/result/token/...}`；`code=0` 成功，`10001` 参数错误、`10002` 无权限、`10005` 未登录、`10007` 限流、`99999` 内部错误，`20004` 起为牌桌业务拒绝（HTTP 200）。完整协议、轮询循环与错误码见 [`docs/protocol.md`](docs/protocol.md)。

鉴权：`Authorization: Bearer <token>` 或 `X-Token: <token>`。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/healthz` | 健康检查（含 MySQL Ping），直接返回 `{status}` |
| POST | `/register` | `{nickname,password,invite_code}` → `{user_id,token,view}` |
| POST | `/login` | `{nickname,password}`（`account` 为别名）→ `{user_id,token,view}` |
| POST | `/logout` | 使当前 token 失效 |
| POST | `/tables` | `{bot_count 0..3}`，开桌并让本人坐 0 号位 |
| GET | `/tables` | 牌桌摘要列表 |
| GET | `/system-bots` | 系统机器人档案列表 |
| POST | `/commands` | 牌桌命令，见下 |
| GET | `/view?tableId=&sinceSeq=&snapshot=` | 当前/指定牌桌视图与增量事件 |
| GET | `/ledger` | 本人金币与 stint 记录 |
| GET | `/settlements?limit=` | 本人最近结算历史（默认 20、上限 100） |

命令通用字段：`table_id`、`seq`、`kind`，按 kind 追加字段。`kind`：1 入座（`seat_index` 可选）、2 离座、3 开手（host）、4 定缺（`hand_id`,`dingque_suit`）、5 出牌（`hand_id`,`tile{suit,rank}`,`view_seq`）、6 收桌（host）、7 添加机器人（`bot_id`）、8 移除机器人（`seat_index`）、9 鸣牌（`hand_id`,`claim_kind`,`tile`,`window_id`,`view_seq`；`from_seat` 可选）、10 过牌（`hand_id`,`window_id`,`view_seq`）。

`suit`：1 万、2 条、3 筒；`rank`：1–9。`claim_kind`：1 碰、2 直杠、3 胡、5 暗杠、6 补杠。自己回合的自摸/暗杠/补杠也走 kind 9，`window_id` 留空。`view_seq` 在出牌、鸣牌、过牌时校验；鸣牌/过牌还要求 `window_id` 与当前窗口一致。视图返回 `next_command_seq`，客户端应使用该值作为下一条命令的 `seq`。

事件 kind：1 `TableCreated`、2 `PlayerSeated`、3 `PlayerPendingLeave`、4 `PlayerLeft`、5 `TableEnded`、6 `HostChanged`；20 `HandStarted`、21 `TilesDealt`（私有）、22 `DingqueChosen`、23 `DingquePhaseEnded`、24 `TileDrawn`（私有）、25 `TileDiscarded`、26 `TurnStarted`、27 `HandEnded`、28 `HandSettled`、29 `ClaimWindowStarted`（`window_id,turn_seq,rob_kong`）、30 `ClaimResolved`（`window_id,from_seat,tile,seat_index,kind,all_pass`）、31 `MeldFormed`（`from_seat`）、32 `HuDeclared`（`self_draw,rob_kong,after_kong,last_tile,fans,fan_total,multiplier`）。私有事件对其他人不可见，事件 seq 允许出现空洞。

视图按观察者过滤：`turn_options` 只对行动者可见，`claim_window.options` 只对本人且尚未响应时可见；`wins`、`melds`、`is_won`、`scoreboard` 公开；`revealed_tiles` 仅在已胡或本手结束时填充。`scoreboard` 是实时分数（`Hand.ScoreLedger` 汇总），`settlement` 是最终结算（含查叫明细 `hua_zhu`/`tings`/`ting_fan_total`/`ting_multiplier` 与 `items` 收支明细）。座位上的 `session_delta` 是本桌累计净分（含机器人、公开），本人视图的 `my_coins` 是已落库金币。

## 持久化

- `users`、`player_resources`、`stints`、`hand_settlements`、`system_bots` 五张表，全部 InnoDB/utf8mb4；时间与 ID 为 `BIGINT UNSIGNED`，可负分数用有符号 `BIGINT`，无 JSON/TINYINT 列。
- 房间、座位、手牌、事件只存在于内存；服务重启后牌桌消失。
- 每手结束后真人结算立即落库：`hand_settlements` 以 `(hand_id,user_id)` 为主键幂等写入 `delta_coins`（可负），同事务累加 `player_resources.coins` 与 `stints.exit_resources`。机器人不写结算行、不建资源行。
- 落库失败时每 5 秒重试，成功前禁止开新局；收桌在结算未落库时失败封闭，不会丢账。
- stint 的 `entry` 恒为 0；`exit_resources` 是每手累加的净分，`end_time` 只在离座/收桌/启动对账时关闭。
- 启动时把所有 `end_time=0` 的 stint 仅关闭 `end_time`，不触碰金币与 `exit_resources`。
- `GET_LOCK('mahjong-server:<db>')` 保证同一数据库只跑一个进程；**不支持多实例部署**。
- 会话 token 只存进程内（24h TTL），重启后需重新登录。

## 测试

```bash
go test ./... -count=1
go test ./... -race -count=1
```

测试仅使用标准库 `testing` 与手写 fake，不引入 mock 框架；牌墙、手牌、Actor、Manager、投影、登录与 HTTP 层均为纯内存测试，不依赖 MySQL。`src/manager/dal/mysqlstore/txn_integration_test.go` 是 opt-in 的 MySQL 集成测试：未设置 `MAHJONG_TEST_MYSQL_DSN` 时跳过。
