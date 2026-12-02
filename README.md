# 四川麻将 Web 后端

单进程多桌的四川麻将后端。支持四席准备、掷骰定庄和换三张，以及 108 张牌墙、定缺、摸打轮转、碰/杠/胡、一炮多响、抢杠、刮风下雨、番型结算、荒庄查大叫/查花猪、在座记账、系统机器人和真人打法提示。

每手结束后玩家与机器人的分数立即落库（可正可负），机器人复用 `stints`、`hand_settlements`、`player_resources` 表记账，身份仍来自 `system_bots`。大厅提供按已落库金币排序的正分排行榜，真人与机器人一起排名。系统机器人按身份选用三套参数之一，由「精确向听表 + 启发式评分 + 中盘净分规划」的引擎决策，失败时由 Actor 机械兜底。

## 架构

- **Manager**（`src/service/table/manager.go`）：单进程内的多桌注册表，维护 `rooms`、一人一桌的 `userIndex` 预留、`max_tables` 上限、收桌后 60 秒墓碑；按 `table_id` 路由命令与视图。数字桌号从 1 递增，同一数据库重启后从已用桌号继续。
- **Actor**（`src/service/table/actor.go`）：每桌一个串行 goroutine，独占该桌运行时状态；命令、视图、内部定时事件都通过 channel 进入，无锁并发。
- **事件总线与 Projector** 为每桌维护独立日志，序号单调递增，容量 4096。`TilesDealt`、`TileDrawn` 只发给事件发生时的持牌账号。
- **命令幂等**：每个用户每桌独立命令序号。重复发送同一命令和 seq 时重放结果。同一 seq 对应不同命令或序号落后时返回 `StaleSequence`，失败的命令同样消费 seq。离座后序号重置，重新入座从 1 开始。
- **手牌流程**（`src/service/table/`、`src/service/hand/`）从四席准备开始，依次进入掷骰、发牌、换三张、定缺、摸打和结算。弃牌有可选鸣牌时先完成确认，再摸牌或荒庄。始终保持 `墙 + 手牌 + 副露 + 弃牌 + 胡牌张 == 108`。
- **座位生命周期**：手内离座转 `PendingLeave`，由计时器加速代打，本手结束后释放；断线超过宽限走同一路径；房主离开时转移房主；最后一名真人离开自动收桌，进行中的手只结算已发生的得分。
- **规则引擎**：`src/domain/rule` 的 `Sichuan` 无状态实现完整血战规则，生产由 `mod/server` 注入；`Stub` 保留作为测试默认。
- **机器人**：`src/service/bot` 的 `Engine` 是无状态决策引擎（精确向听查表、启发式评分与中盘净分规划），Actor 通过 `Observe` 构造只含公开信息的 `Observation` 并异步调度；引擎失败/超时后走机械兜底（定缺选最少花色、出牌优先缺门/刚摸的牌，有胡先胡），不会卡住鸣牌窗口。详见下文「系统机器人」。
- **打法提示**：真人是当前行动者时，Actor 使用默认参数的 `Engine` 在 250ms 预算内异步计算建议，只写进本人视图的 `hand.action_hint`，不发事件、不推进 `seq`。行动者、阶段、回合或鸣牌窗口一变即作废；超时、报错或校验不通过时不给建议。`Deps.HintDecider` 为 nil 时整个功能关闭。

## 四川规则与计分

- 每手四席准备才开始。第一手按座位依次掷两颗骰子，点数和最大者坐庄，最高分并列者按座位顺序重掷。后续由上一手最先胡牌的座位坐庄，无人胡沿用上一手庄位。同一炮多人胡按服务端的座位结算顺序确定首位。
- 庄家每手另掷两颗骰子，按总点数决定换三张的方向。1、3、7、11 和对家互换，2、6、10 顺时针给右家，4、8、12 逆时针给左家。5、9 由庄家重新掷两颗骰子，每次重掷有 15 秒。四家各确认三张同花色手牌后同时交换，再定缺。
- 服务端先洗好完整 108 张墙牌，按庄家骰点确定开门方并切墙。依座位抓三轮四张，庄家跳牌至 14 张，其余各 13 张。正常摸牌取墙头，杠后补牌取墙尾，两个方向共用同一剩余牌墙。
- 4 人血战到底，108 张（万/条/筒，无字牌）。四家暗选定缺并同时亮出花色。定缺后必须先打完缺门牌，不能吃。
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
| 龙七对 / 清七对 | 5 |
| 清龙七对 | 6 |

加番各 +1、可叠加：门清（没有碰或杠，暗杠也取消门清）、断幺九、自摸、杠上花、杠上炮、抢杠胡、金钩钓（4 个明副露单钓将，与门清互斥；暗杠不算明副露）、海底捞月（仅自摸最后一张）、每个“根”（四张同牌，含杠；龙七对/清龙七对吸收首根，后续根才 +1）。

倍数 = `2^(总番-1)`，1 番=1 倍、2 番=2 倍，不封顶。本期定死的边界：七对不能带暗杠；绝张也算听（候选牌已持有 4 张则跳过）；海底只认自摸；结束原因优先级 3 胡 > 牌墙空 > 收桌。

## 系统机器人

系统名册有六只机器人，每桌最多坐三只。后端按身份选用基于 `arena-v6-kong-k1-w125` 的固定参数：团子/噜噜是均衡型，直接使用完整默认参数；猫咪/小猪是做牌型，在默认上抬高 `fan`、`pure`、`pairs`、`triplet_follow`；鹅/犇犇是快攻型，抬高 `distance`、`acceptance`、`pong`、`kong` 并压低 `pure`。对外的机器人档案包含编号、用户 ID、昵称和头像。

决策链路：

- `Observation` 只含公开信息：自己的手牌与刚摸的牌、换出牌、公开副露、定缺、弃牌历史、手牌数和账本。每次决策新建一个无状态 `Policy`：手牌编码进精确单花色向听表（5^9 项，进程内 `sync.Once` 构建一次），再按统一流程打分取最大。随机性只来自换三张采样（固定种子 `123456789`），同一观察必然得到同一决策。
- 动作枚举：换三张枚举所有同花色三张组合（排序去重）；定缺枚举三门；回合按 `TurnOptions` 放胡/暗杠/补杠，再放合法弃牌（手牌仍有缺门牌时只列缺门牌，与规则校验一致）；鸣牌按 `MyOptions` 放胡/杠/碰，最后总有过。只有一个合法动作时直接返回。`pong_followup` 在碰后按补一次出牌前瞻修正碰的评分，`kong_receipts` 在多个已听杠与过/出牌之间按续行收益择优。
- 基础评分：向听距离、有效进张（按可见牌与读牌计剩余张数）、听牌期待值 `waits`、番值 `fan`（按真实番表估倍数的凸性，`fan_3_wait` 给听三番牌加权）、清一色纯度 `pure`、对对手听牌概率与赔额的危险折扣 `defense`、碰牌收益 `pong`、杠收益 `kong`、清缺成本 `void`、尾盘 `endgame`；`lookahead`、`project_wait`、`settlement_points`、`pairs` 分别控制一摸前瞻、听牌投影、查大叫/查花猪估值和七对路线，`triplet_open`/`triplet_follow` 控制碰碰胡路线的活跃度，`early_pong_*` 在牌墙后段奖励抢节奏的碰与后续杠。`opening_routes` 按起手向纯色/碰碰/七对升级的进张潜力加成分，`route_lookahead`/`route_actions` 在牌墙 ≥ 22 时对距离 ≤ 2 的候选做升级路线前瞻。
- 胡牌取舍：轮到自己摸牌的自摸、抢杠和杠后胡必接。点炮胡在 `win_ev` 开启、牌墙 ≥ 12、至少两名对手未胡、倍数 ≤ 4 且自己已听牌时进入比较：`wait_receipts` 开启（默认）时用 `readyRace` 有限期续行 DP，结合家家听牌威胁（`pass_threat_margin`、`threat_posture`）判断「弃胡继续打」是否更优；否则回退到 `takeOfferedRon` 的静态模型，`allow_ron_after_pass` 控制过胡后是否还能胡同一张。自摸在倍数 ≤ `self_draw_max_multiplier`、牌墙 ≥ `self_draw_min_wall` 时也会比较清一色/碰碰/七对升级路线的期望。
- 中盘净分规划：牌墙落在 `ev_min_wall`–`ev_max_wall`（默认 8–35）且 `ev_own`/`ev_claims` 开启时，把距离 ≤ 1 的弃牌/过/碰候选收集为计划。`pickNetPlan` 以普通分最高者为基准，在 `ev_shape` 内按普通分稳定排序候选，最多比较 3 个；`planNet` 给每个计划估算打到终局的净分——已听牌用 `readyRace` 有限期 DP（对手自摸、互相点炮与退役、牌墙摸完的结算，默认 `settlement_model` 按对手听牌估值折算查叫赔额），未听牌用 `advanceToTenpai` 的指数等待模型（按听牌延迟扣减对手成本与税额），再减去 `ev_risk` 倍的危险牌点炮期望；换计划的边缘由 `ev_edge`、基准已听牌时的 1.7 分先行风险、`ev_exposure_edge` 副露风险控制。`ev_model` 关闭时退回静态近似；`value_candidates`/`value_candidate_guard`（默认关闭）按机会价值并入两个候补计划。
- 换三张：默认按换回牌形的清缺成本、向听期待值与 `opening_routes` 的进张潜力选最优组合，`exchange_gift` 缩放送出的进张价值，`exchange_route`（七对/龙七对/碰碰胡路线）默认 0.11，`exchange_pairs` 控制保留对子的灵活性评分（默认关闭）；`exchange_receiver`（模拟下家或对家接牌后扣减其价值）和 `exchange_rollout`（对静态前 5 名各做 36 次 rollout）默认关闭，可直接用 JSON 调参评测。
- 防守：按对手公开定缺、牌河与副露推算每家的听牌概率与番额危险，汇总成每张牌的弃牌危险；模型同时把被摸走/被碰走的进张风险折算为未来的漏打成本，参与净分规划。`defense_future`/`defense_high_fan` 默认关闭，开启后追加副露听牌的未来风险与高番点炮加罚。读数：`read_wall`（默认 0.25）按副露与牌河估牌墙偏置，`read_stock`（默认开启）把换三张被对方留下的牌从可摸牌中剔除，`read_threat`/`read_release`/`read_avoidance` 默认关闭，`self_draw_read` 在自摸取舍时临时启用同一套读数。

参数与失败处理：

- `Config` 与 arena 的 70 个浮点权重一一对应（JSON 键与 arena profile 相同，`version="arena-v6-kong-k1-w125"`）。`NewEngine` 校验范围（`ev_*` 在 [0,20]，`ev_min_wall`/`ev_max_wall` 在 [0,64]，`value_candidates` 在 [0,2]，`read_*`/`value_candidate_guard`/`allow_ron_after_pass`/`settlement_model` 等开关在 [0,1]，`self_draw_max_multiplier` ∈ {0,2,4}，其余 [-20,20]，全部有限，且 `ev_min_wall ≤ ev_max_wall`），不合法时回落默认快照；golden 测试锁定 70 个默认值，改默认需显式更新。
- 实测决策 p50 0.05ms、均值 0.27ms、p99 ≤ 3.9ms（200 场 × 16 手共 215,946 个决策），远低于 Actor 5.5 秒安全超时与 250ms 打法提示预算。向听表约 1.95M 项、15.6MB，由 `NewEngine` 预热。
- 引擎报错、超时或返回非法动作时，Actor 仍按机械规则兜底（有胡先胡、定缺选最少花色、出牌优先缺门/刚摸的牌），不会卡住鸣牌窗口。

`arena-v6-kong-k1-w125` 默认参数的验收与复测方法（对拍 C++ 参考实现）：

- 对拍：影子捕获服务把 arena 的每个决策请求记下并转给 arena 的 C++ 参考实现，`TestArenaParityCorpus` 在 Go 侧重放同一条请求并按语义比较（换三张比排序后的牌集、定缺比花色、回合/鸣牌比 kind+牌，过牌忽略牌）。默认 profile 64 个独立 seed × 16 手共 17,347 个决策全部一致；九个可选特性 profile（`exchange_pairs`、`exchange_receiver`、`exchange_rollout`、`read_threat`、`read_release`/`read_avoidance`、`value_candidates`、`kong_tempo`/`kong_linear`/`kong_rob`/`kong_edge`、`defense_future`/`defense_high_fan`/`threat_posture`/`pass_threat_margin`，以及以上全部叠加）各 8 个独立 seed × 16 手共 19,453 个决策全部一致；做牌型与快攻型实际 profile 各 16 个独立 seed × 16 手共 4,405 / 4,279 个决策全部一致。Go 与参考实现逐决策一致，强度与参考实现相同。
- 复现：捕获语料每行是 `{"request": ..., "action_index": ...}`；设置 `MAHJONG_PARITY_CORPUS=<语料 JSONL>`（可选 `MAHJONG_PARITY_PROFILE=<profile JSON>` 覆盖默认参数）运行 `go test -run TestArenaParityCorpus ./src/service/bot/`。arena 工作树用 `bot/server.py` 起 C++ 参考实现，`mahjong-bot-arena` / `bot/benchmark.py --variant ... --reference ...` 可做同 seed 配对评测。
- 内嵌规则全场：4 个 Go `Engine` 跑 200 场 × 16 手（215,946 个决策），零故障、零兜底、零决策错误，每个 session 分数零和；1 个 `Engine` + 3 个 `Mechanical` 同规模（同 200 个 seed）净分 **+17.3/手**、第一率 100%、胜率 69.7%。仓库内 `src/service/bot/arena` 提供无头全场对局夹具（`RunSession`/`SummarizeSessions`），用于回归零兜底与零和校验。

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
  service/bot              机器人决策引擎（精确向听、防守、净分规划、换三张）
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

自己回合的自摸、暗杠或补杠选项也在 30 秒后关闭，出牌仍使用原来的 60 秒期限。出牌倒计时和鸣牌倒计时分别发给当前出牌人和拥有未提交选项的玩家。机器人操作延迟为 0.5 到 2 秒，掷骰结果保留 1.5 秒。旧配置文件中的对局时长字段会被忽略。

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
| GET | `/system-bots` | 系统机器人档案列表 |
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
