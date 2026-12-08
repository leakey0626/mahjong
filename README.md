# 四川麻将 Web 后端

单进程多桌的四川麻将后端。支持四席准备、掷骰定庄和换三张，以及 108 张牌墙、定缺、摸打轮转、碰/杠/胡、一炮多响、抢杠、刮风下雨、番型结算、荒庄查大叫/查花猪、在座记账、系统机器人和真人打法提示。

每手结束后玩家与机器人的分数立即落库（可正可负），机器人复用 `stints`、`hand_settlements`、`player_resources` 表记账，身份来自 `system_bots`。大厅提供按已落库金币排序的正分排行榜，真人与机器人一起排名。九只系统机器人按 S、A、B 级选用对应的麻将策略。

## 架构

- **Manager**（`src/service/table/manager.go`）：单进程内的多桌注册表，维护 `rooms`、一人一桌的 `userIndex` 预留、`max_tables` 上限、收桌后 60 秒墓碑；按 `table_id` 路由命令与视图。数字桌号从 1 递增，同一数据库重启后从已用桌号继续。
- **Actor**（`src/service/table/actor.go`）：每桌一个串行 goroutine，独占该桌运行时状态；命令、视图、内部定时事件都通过 channel 进入，无锁并发。
- **事件总线与 Projector** 为每桌维护独立日志，序号单调递增，容量 4096。`TilesDealt`、`TileDrawn` 只发给事件发生时的持牌账号。
- **命令幂等**：每个用户每桌独立命令序号。重复发送同一命令和 seq 时重放结果。同一 seq 对应不同命令或序号落后时返回 `StaleSequence`，失败的命令同样消费 seq。离座后序号重置，重新入座从 1 开始。
- **手牌流程**（`src/service/table/`、`src/service/hand/`）从四席准备开始，依次进入掷骰、发牌、换三张、定缺、摸打和结算。弃牌有可选鸣牌时先完成确认，再摸牌或荒庄。始终保持 `墙 + 手牌 + 副露 + 弃牌 + 胡牌张 == 108`。
- **座位生命周期**：手内离座转 `PendingLeave`，由计时器加速代打，本手结束后释放；断线超过宽限走同一路径；房主离开时转移房主；最后一名真人离开自动收桌，进行中的手只结算已发生的得分。
- **规则引擎**：`src/domain/rule` 的 `Sichuan` 无状态实现完整血战规则，生产由 `mod/server` 注入；`Stub` 保留作为测试默认。
- **机器人**：Actor 通过 `Observe` 收集该座位可见的牌局信息，异步调用该机器人等级的决策引擎。引擎失败或超时时按规则兜底，定缺选最少的花色，出牌优先缺门或刚摸的牌，有胡先胡。
- **打法提示**：真人可行动时，Actor 调用 S 级机器人共用的 `mahjong-s-high-budget-discard` 引擎，在 3 秒预算内异步计算建议。提示只写进本人视图的 `hand.action_hint`，不发事件、不推进 `seq`。行动者、阶段、回合或鸣牌窗口变更后提示立即失效。超时、报错或校验不通过时省略提示。`Deps.HintDecider` 为 nil 时关闭此功能。

## 四川规则与计分

- 每手四席准备才开始。第一手按座位依次掷两颗骰子，点数和最大者坐庄，最高分并列者按座位顺序重掷。后续由上一手最先胡牌的座位坐庄，无人胡沿用上一手庄位。同一炮多人胡按服务端的座位结算顺序确定首位。
- 庄家每手另掷两颗骰子，按总点数决定换三张的方向。1、3、7、11 和对家互换，2、6、10 顺时针给右家，4、8、12 逆时针给左家。5、9 由庄家重新掷两颗骰子，每次重掷有 15 秒。四家各确认三张同花色手牌后同时交换，再定缺。
- 服务端先洗好完整 108 张墙牌，按庄家骰点确定开门方并切墙。依座位抓三轮四张，庄家跳牌至 14 张，其余各 13 张。正常摸牌取墙头，杠后补牌取墙尾，两个方向共用同一剩余牌墙。
- 4 人血战到底，108 张（万/条/筒，无字牌）。四家暗选定缺并同时亮出花色。定缺后不能吃；手里还有缺门牌时其他花色也可以打出（界面仍会优先提示缺门牌）。
- 胡牌后退出后续摸打与赔付；3 人胡或牌墙摸完结束本手。一炮多响时同一张弃牌所有可胡者都胡，点炮者分别支付；抢杠胡同样可多家。已胡玩家不再支付杠分与胡分。
- 鸣牌优先级依次为胡、杠、碰。牌墙最后一张打出后只可胡，所有玩家过牌则荒庄。暗杠不可抢，补杠可被抢杠胡。
- 刮风下雨即时入账：直杠由放杠者付 2×底分，补杠每个未胡玩家付 1×，暗杠每个未胡玩家付 2×。
- 荒庄只结算未胡玩家：花猪赔每个非花猪未胡玩家 16×底分且不再参与查大叫；非花猪未听牌者赔每个听牌者其最大可能番；不退税。第 3 家胡牌立即结束，不做查叫；收桌只汇总已发生的杠/胡账本。
- 底分 1，不封顶；最终结算零和，玩家本手分数可正可负，每手结束后立即落库。

牌型取最大，再加番：

| 牌型 | 番 |
|---|---|
| 平胡 | 1 |
| 碰碰胡 | 2 |
| 七对 / 清一色 | 3 |
| 清碰（清一色+碰碰胡） | 4 |
| 龙七对 | 4 |
| 清七对 | 5 |
| 清龙七对 | 6 |

加番各 +1、可叠加：门清（没有碰或杠，暗杠也取消门清）、断幺九、自摸、杠上花、杠上炮、抢杠胡、金钩钓（4 个明副露单钓将，与门清互斥；暗杠不算明副露）、海底捞月（仅自摸最后一张）、每个“根”（四张同牌，含杠；龙七对和清龙七对的根计入基础番型）。

倍数 = `2^(总番-1)`，1 番=1 倍、2 番=2 倍，不封顶。本期定死的边界：七对不能带暗杠；绝张也算听（候选牌已持有 4 张则跳过）；海底只认自摸；结束原因优先级 3 胡 > 牌墙空 > 收桌。

## 系统机器人

系统名册沿用 `tex` 和 `tex-fe` 的九只机器人名称和头像，每桌最多坐三只。入座玩家可以指定机器人，也可以用「随机挑选」从尚未入座的机器人中随机填满空位。

| 等级 | 机器人 | 决策引擎 |
|---|---|---|
| S | 鹅、团子、猫咪 | `mahjong-s-high-budget-discard` |
| A | 噜噜、犇犇、小猪 | 快胡型，普通弃牌使用带点炮风险校准的摸牌前瞻 |
| B | 小灰、小黄、小鹅 | 做牌型，使用较高的 `fan`、`pure`、`pairs`、`triplet_follow` 权重 |

服务启动时补齐系统档案。原有机器人的账号编号和历史积分继续对应原来的身份。`GET /system-bots` 返回编号、用户 ID、昵称、头像和等级。

S 级使用 `mahjong-bot-debugger` 的默认候选策略。换三张按领先组合的估值差异自适应增加样本，定缺联合评估清缺速度和后续收益。出牌比较常规进度、点炮风险和高番路线。对入围的弃牌及符合条件的碰、杠、胡决策，引擎在相同的采样牌局上复核预期结算分。

各级共用 `Observation`，其中包括自己的手牌与刚摸的牌、换出的牌、公开副露、定缺、弃牌历史、手牌张数和账本，不读取其他玩家的暗牌或牌墙顺序。引擎报错、超时或返回非法动作时，Actor 执行兜底动作。

A、B 级共用均衡型引擎的基础决策。A 级普通弃牌使用自适应摸牌前瞻和点炮风险校准，对高番、清一色、七对和碰碰胡使用较低权重，有自摸机会时直接胡。B 级更重视做牌，在出牌和碰牌时评估刻子路线，并降低基础防守和预期点炮赔分的权重。下文涉及搜索时，以对应配置已启用为准。

- 每次决策新建一个无状态 `Policy`，使用精确单花色向听表（5^9 项）和下列规则评分。换三张用固定随机种子 `123456789` 采样。
- 动作枚举：换三张枚举所有同花色三张组合（排序去重）；定缺枚举三门；回合按 `TurnOptions` 放胡/暗杠/补杠，再放合法弃牌（手牌仍有缺门牌时只列缺门牌，优先清缺）；鸣牌按 `MyOptions` 放胡/杠/碰，最后总有过。只有一个合法动作时直接返回。`pong_followup` 在碰后按补一次出牌前瞻修正碰的评分，`kong_receipts` 在多个已听杠与过/出牌之间按续行收益择优。
- 基础评分：向听距离、有效进张（按可见牌与读牌计剩余张数）、听牌期待值 `waits`、番值 `fan`（按真实番表估倍数的凸性，`fan_3_wait` 给听三番牌加权）、清一色纯度 `pure`、对对手听牌概率与赔额的危险折扣 `defense`、碰牌收益 `pong`、杠收益 `kong`、清缺成本 `void`、尾盘 `endgame`；`lookahead`、`project_wait`、`pairs` 分别控制一摸前瞻、听牌投影和七对路线，`triplet_open`/`triplet_follow` 控制碰碰胡路线的活跃度，`early_pong_*` 在牌墙剩余超过 32 张时奖励抢节奏的碰与后续杠。`opening_routes` 按起手向纯色/碰碰/七对升级的进张潜力加成分，`route_lookahead` 在牌墙 ≥ 22 时对距离 ≤ 2 的弃牌候选做升级路线前瞻，`route_actions` 调整碰、杠和点炮胡的路线估值。
- 抢杠和杠后胡直接接。普通点炮胡在牌墙 ≥ 12、至少两名对手未胡、倍数 ≤ 4 且自己已听牌时，用有限期 `readyRace` 比较接胡与继续打的收益。过胡后的续行仍估算后续的点炮胡机会，`win_ev` 和 `wait_receipts` 调整接胡门槛。普通自摸在倍数 ≤ `self_draw_max_multiplier`、牌墙 ≥ `self_draw_min_wall` 时比较继续做清一色、碰碰胡和七对的收益。
- 中盘净分规划在牌墙落入 `ev_min_wall`–`ev_max_wall`（默认 8–35）时生效。`ev_own` 和 `ev_claims` 分别控制弃牌和鸣牌规划。`pickNetPlan` 以普通分最高者为基准，在 `ev_shape` 范围内按普通分稳定排序，优先比较前三个候选，听牌时可多比较一个候选。`planNet` 对已听牌的候选用 `readyRace` 估算自摸、点炮、对手退役和查叫赔额，对一向听的候选用 `advanceToTenpai` 估算进听时间与净分。改选门槛计入 `ev_edge`、`ev_risk` 和副露风险 `ev_exposure_edge`。
- 普通弃牌回合运行自适应前瞻：按普通分取前四个候选（为更安全的弃牌预留一个槽位），为活刻子路线额外保留一个候选；领先估值接近时，按进张敏感度挑至多三个摸牌做第二摸复核，只比较同一视野的估值。搜索中的点炮赔付按余墙与预计番值分档校准，默认模型由 600 桌实测弃牌赔付拟合。鸣牌窗口和碰后弃牌用同一套净分估值比较碰/过与碰后弃牌；适用局面还为活刻子路线评估对手放牌与自摸事件，`triplet_open`/`triplet_follow` 之外的路线估值在此复用。
- 换三张按换回牌形的清缺成本、向听期待值和 `opening_routes` 的进张潜力选组合。`exchange_gift` 调整送出牌的价值，`exchange_route`（默认 0.11）调整七对、龙七对和碰碰胡的成形潜力。
- 防守模型按对手公开定缺、牌河和副露估计听牌概率与赔额，汇总每张弃牌的点炮危险，并将未来弃牌的点炮成本纳入净分规划。`read_wall`（默认 0.25）按副露与牌河估算牌墙偏置，`read_stock` 根据换三张掌握的留牌信息调整可摸牌数。`self_draw_read` 在自摸取舍时细化估计。

仓库内的无头对局夹具使用 Go 决策引擎和血战规则，覆盖完整对局、兜底次数与分数零和校验。运行 `go test ./src/service/bot/...` 可执行决策引擎和无头对局测试。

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
  service/bot              机器人观察、决策接口和 A/B 级引擎
  service/bot/discardroutepreservation  S 级机器人和打法提示引擎
  service/bot/arena        无头对局与配对评测夹具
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
  "disconnect_leave_seconds": 120,
  "pending_leave_action_delay_seconds": 1,
  "disconnect_scan_interval_seconds": 10,
  "enable_bots": true
}
```

所有牌桌使用后端固定时限。

| 阶段 | 时限 | 到时处理 |
|---|---|---|
| 准备 | 等四席确认 | 继续等待 |
| 掷骰 | 15 秒 | 代掷 |
| 换三张 | 60 秒 | 代选 |
| 定缺 | 30 秒 | 代选 |
| 出牌 | 60 秒 | 代打 |
| 碰、杠、胡确认 | 30 秒 | 过 |

自己回合的自摸、暗杠或补杠选项也在 30 秒后关闭，出牌仍使用原来的 60 秒期限。出牌倒计时和鸣牌倒计时分别发给当前出牌人和拥有未提交选项的玩家。机器人操作延迟为 0.5 到 1 秒，掷骰结果保留 1.5 秒。旧配置文件中的对局时长字段会被忽略。

## HTTP 协议

前后端交互与 tex 一致：纯 HTTP 短轮询，无 WebSocket。所有响应统一为 `{base_resp:{code,message}, view/result/token/...}`；`code=0` 成功，`10001` 参数错误、`10002` 无权限、`10005` 未登录、`10007` 限流、`99999` 内部错误，`20004` 起为牌桌业务拒绝（HTTP 200）。完整协议、轮询循环与错误码见 [`docs/protocol.md`](docs/protocol.md)。

鉴权：`Authorization: Bearer <token>` 或 `X-Token: <token>`。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/healthz` | 健康检查（含 MySQL Ping），直接返回 `{status}` |
| POST | `/register` | `{nickname,password,invite_code}` → `{user_id,token,avatar,view}` |
| POST | `/login` | `{nickname,password}`（`account` 为别名）→ `{user_id,token,avatar,view}` |
| POST | `/logout` | 使当前 token 失效 |
| GET | `/me/avatar` | 读取当前账号头像 |
| PUT | `/me/avatar` | 以 `{avatar}` 保存 0–8 中的一个头像编号 |
| POST | `/tables` | `{bot_count 0..3}`，开桌并让本人坐 0 号位 |
| GET | `/tables` | 大厅房间列表，包含入座状态及在座玩家的昵称与头像 |
| GET | `/system-bots` | 九只系统机器人的档案和等级 |
| GET | `/leaderboard` | 金币为正的前五名玩家与机器人 |
| POST | `/commands` | 牌桌命令，见下 |
| GET | `/view?tableId=&sinceSeq=&snapshot=&spectatorSeat=` | 当前/指定牌桌视图与增量事件 |
| GET | `/ledger` | 本人金币与 stint 记录 |
| GET | `/settlements?limit=` | 本人最近结算历史（默认 20、上限 100） |

命令通用字段为 `table_id`、`seq`、`kind`。`kind=3` 表示当前座位准备，`kind=11` 由轮到的座位提交掷骰，`kind=12` 以 `tiles` 提交三张同花色手牌，`kind=14` 让观战者预定一只机器人座位并在本手结束后自动入座，`kind=15` 用随机不重复的机器人填满所有空位。碰、杠、胡用 `kind=9`，过用 `kind=10`。在自己摸牌后跳过自摸或杠时，`window_id` 留空。完整字段和视图见 [HTTP 协议](docs/protocol.md)。

`suit`：1 万、2 条、3 筒；`rank`：1–9。`claim_kind`：1 碰、2 直杠、3 胡、5 暗杠、6 补杠。自己回合的自摸/暗杠/补杠也走 kind 9，`window_id` 留空。`view_seq` 在出牌、鸣牌、过牌时校验；鸣牌/过牌还要求 `window_id` 与当前窗口一致。视图返回 `next_command_seq`，客户端应使用该值作为下一条命令的 `seq`。

定缺确认事件（kind=22）只对本人提供具体花色，定缺结束事件（kind=23）以 `suits` 按座位公布四家花色。发牌和摸牌事件只对本人可见，因此不同观察者收到的事件序号可能有空洞。事件枚举和载荷见 [HTTP 协议](docs/protocol.md)。

操作选项只发给有权且尚未响应的玩家。明确请求指定牌桌的观战视角时，未入座的观察者可以读取该席位的手牌，但没有操作权限。进行中的牌局公开胡牌状态和胡牌张，胡牌者本人可见自己的番型和倍数，`scoreboard` 只汇总公开杠分。结算时亮出所有本手玩家的完整手牌和胡牌得分，点炮或抢杠胡的胡牌张附在 `revealed_tiles` 末尾。`settlement` 包含最终收支、番型、查叫和查花猪明细，`hand.players` 保留本手的原始玩家，即使有人在手后补位。`session_delta` 是本桌累计净分，`my_coins` 是本人已落库金币。

## 持久化

- `users`、`player_resources`、`stints`、`hand_settlements`、`system_bots` 五张表，全部 InnoDB/utf8mb4；时间与 ID 为 `BIGINT UNSIGNED`，可负分数用有符号 `BIGINT`，无 JSON/TINYINT 列。
- 房间、座位、手牌、事件只存在于内存；服务重启后牌桌消失。
- 每手结束后玩家与机器人结算立即落库：`hand_settlements` 以 `(hand_id,user_id)` 为主键幂等写入 `delta_coins`（可负），同事务累加 `player_resources.coins` 与 `stints.exit_resources`。机器人入座时同样创建 stint，机器人昵称与头像仍取自 `system_bots`，不写 `users`。
- 落库失败时每 5 秒重试，成功前禁止开新局；收桌在结算未落库时失败封闭，不会丢账。
- stint 的 `entry` 恒为 0；`exit_resources` 是每手累加的净分，`end_time` 只在离座/收桌/启动对账时关闭。
- 启动时把所有 `end_time=0` 的 stint 仅关闭 `end_time`，不触碰金币与 `exit_resources`。
- `GET_LOCK('mahjong-server:<db>')` 保证同一数据库只跑一个进程；**不支持多实例部署**。
- 会话 token 只存进程内（7 天 TTL），重启后需重新登录。

## 测试

```bash
go test ./... -count=1
go test ./... -race -count=1
```

测试仅使用标准库 `testing` 与手写 fake，不引入 mock 框架；牌墙、手牌、Actor、Manager、投影、登录与 HTTP 层均为纯内存测试，不依赖 MySQL。`src/manager/dal/mysqlstore/txn_integration_test.go` 是 opt-in 的 MySQL 集成测试：未设置 `MAHJONG_TEST_MYSQL_DSN` 时跳过。
