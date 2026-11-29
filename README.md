# 四川麻将 Web 后端

单进程多桌的四川麻将后端。支持四席准备、掷骰定庄和换三张，以及 108 张牌墙、定缺、摸打轮转、碰/杠/胡、一炮多响、抢杠、刮风下雨、番型结算、荒庄查大叫/查花猪、在座记账和系统机器人。

每手结束后真人的分数立即落库（可正可负），机器人分数只留在内存视图、不写任何系统账户。系统机器人（团子/猫咪/鹅）共用同一套均衡策略：定缺、出牌、碰/杠/胡、自摸与主动杠全部由规则感知的启发式引擎决策，失败时由 Actor 机械兜底。

## 架构

- **Manager**（`src/service/table/manager.go`）：单进程内的多桌注册表，维护 `rooms`、一人一桌的 `userIndex` 预留、`max_tables` 上限、收桌后 60 秒墓碑；按 `table_id` 路由命令与视图。数字桌号从 1 递增，同一数据库重启后从已用桌号继续。
- **Actor**（`src/service/table/actor.go`）：每桌一个串行 goroutine，独占该桌运行时状态；命令、视图、内部定时事件都通过 channel 进入，无锁并发。
- **事件总线与 Projector** 为每桌维护独立日志，序号单调递增，容量 4096。`TilesDealt`、`TileDrawn` 只发给事件发生时的持牌账号。
- **命令幂等**：每个用户每桌独立命令序号。重复发送同一命令和 seq 时重放结果。同一 seq 对应不同命令或序号落后时返回 `StaleSequence`，失败的命令同样消费 seq。离座后序号重置，重新入座从 1 开始。
- **手牌流程**（`src/service/table/`、`src/service/hand/`）从四席准备开始，依次进入掷骰、发牌、换三张、定缺、摸打和结算。弃牌有可选鸣牌时先完成确认，再摸牌或荒庄。始终保持 `墙 + 手牌 + 副露 + 弃牌 + 胡牌张 == 108`。
- **座位生命周期**：手内离座转 `PendingLeave`，由计时器加速代打，本手结束后释放；断线超过宽限走同一路径；房主离开时转移房主；最后一名真人离开自动收桌，进行中的手只结算已发生的得分。
- **规则引擎**：`src/domain/rule` 的 `Sichuan` 无状态实现完整血战规则，生产由 `mod/server` 注入；`Stub` 保留作为测试默认。
- **机器人**：`src/service/bot` 的 `Engine` 是无状态启发式决策引擎，Actor 通过 `Observe` 构造只含公开信息的 `Observation` 并异步调度；引擎失败/超时后走机械兜底（定缺选最少花色、出牌优先缺门/刚摸的牌，有胡先胡），不会卡住鸣牌窗口。详见下文「系统机器人」。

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
| 清对（清一色+碰碰胡） | 4 |
| 龙七对 / 清七对 | 5 |
| 清龙七对 | 6 |

加番各 +1、可叠加：门清（没有碰或杠，暗杠也取消门清）、断幺九、自摸、杠上花、杠上炮、抢杠胡、金钩钓（4 个明副露单钓将，与门清互斥；暗杠不算明副露）、海底捞月（仅自摸最后一张）、每个“根”（四张同牌，含杠；龙七对/清龙七对吸收首根，后续根才 +1）。

倍数 = `2^(总番-1)`，1 番=1 倍、2 番=2 倍，不封顶。本期定死的边界：七对不能带暗杠；绝张也算听（候选牌已持有 4 张则跳过）；海底只认自摸；结束原因优先级 3 胡 > 牌墙空 > 收桌。

## 系统机器人

系统固定三只机器人：团子、猫咪、鹅。三者不做风格区分，共用同一个 `Engine` 与同一份均衡 `Config`；身份只影响昵称。

决策链路：

- `Observation` 只含自己的手牌/摸牌、公开弃牌/副露/定缺/手牌数、已胡明牌与公开账本，不含牌墙顺序和其他玩家手牌。
- 定缺：枚举三门，按清缺后的向听/有效进张/番值打分；`EnableDingqueMC` 可换成摸牌采样版，默认关闭。
- 出牌：向听（含七对）+ 有效进张 + 精确番值（调 `rule.EvaluateWin`）+ 未听牌时的番潜力；对 top 候选用不可见牌池无放回采样估计点炮危险，可选叠加剧目进程放大（`danger.progress_weight`）、筋牌折减（`danger.suji_penalty`）与可见三张的壁折减（`danger.visible_wall_penalty`）；`danger.sampling=conditioned` 时隐藏手牌按对手已弃同牌、已弃花色与副露花色加权采样；尾盘默认用有界 rollout：枚举候选弃牌，按采样隐藏手牌与牌墙把剩余牌墙打完（含初始弃牌胡、一炮多响、最后一张海底；`endgame.simulate_claims` 打开后还会模拟碰/直杠、杠后墙尾补牌与杠分），用 `rule.Settle` 精确结算查大叫/花猪，取期望最高者；超时或平局回退「避免花猪 > 保持听牌 > 最大听牌番 > 安全度」。
- 鸣牌：有胡必胡；碰/直杠/补杠比较鸣后手牌与过牌的价值差，补杠乘上被抢杠概率与赔付；`ClaimMargin` 控制最小收益。杠后补牌从不可见池采样，续行出牌按完整进攻模型估值（`Kong.FullContinuation`）。
- 自己回合：先自摸胡，再比较暗杠/补杠与最佳出牌；仍有定缺牌时只打缺门。
- 决策失败/超时由 Actor 兜底：有胡先胡，否则机械出牌或过牌。

强度评测与调参（纯 CPU，无深度学习/GPU）：

- `src/service/bot/arena` 提供无头四人对局：同一 seed 同一牌墙、候选座位轮转；指标含每手均分、和牌、点炮、花猪、听牌、杠与决策 p50/p95/p99。对手池：`production`（冻结生产快照）、`balanced_v2`（`balanced-v3` 之前的冻结快照）、`efficiency`（冻结只比牌效率）、`aggressive`（低防守重番数）、`defensive`（高防守低鸣牌）、`mechanical`（机械规则）、`configured`（指定配置）与四座异构联赛（`production,aggressive,defensive,efficiency`）。
- 评测方法（P0 加固）：
  - 冻结对照：`arena.FrozenProductionConfig()` / `FrozenBalancedV2Config()` / `FrozenEfficiencyConfig()` 是显式完整字面量，配置指纹由 golden 测试锁定，不随 `DefaultConfig()` 漂移；采纳新默认时同一次改动更新 `DefaultConfig`、冻结快照与指纹。
  - 同牌同流：h2h 中候选与基线同 seed、同 `HandId`、同对手池键，逐局重建 decider；`-deterministic` 用固定预算替代墙钟 deadline，结果可复现。
  - 统计与采纳：每次 h2h/eval ≥2000 seeds（8000 座位样本），候选与基线逐 seed 配对，按 seed 聚类 bootstrap 95% CI。采纳规则固定为 `pairedMean > minEffect && clusterLow > 0 && seeds >= 2000 && faulted == 0 && p95 <= maxP95`（可选 `p99 <= maxP99`）；未过线项默认关闭并保留负面报告。
  - 决策预算：`Budget.DecisionLimitMS = 5000` 是算法硬上限（Actor 侧 5.5s 安全超时），采纳门按 `-max-p95-ms 500` 控制算法决策 p95；`BotDelay` 的 0.5~2s 是每个机器人操作前的拟人节奏等待，与决策计算并行、不计入算法门限，也不会截断决策；生产实测 p50 1.7ms / p95 20.9ms / p99 34.4ms（300 seeds，wall-clock，零兜底）。
- 配置门与 held-out 结论（各 2000 个全新 seed、零故障；均分差为每手每座，括号内为聚类 95% CI）：

  | 门 | 配置 | 当前默认 | held-out 结论 |
  |---|---|---|---|
  | P1 番潜力 | `fan_potential_weight` | 1 | 采纳 +0.147（+0.052~+0.248） |
  | P1 听牌期望番 | `wait_fan_mode=copies` | max | 拒绝 +0.023（-0.039~+0.083） |
  | P2 精确危险 | `danger.model=exact` | max | 拒绝 +0.008（-0.076~+0.086） |
  | P3 尾盘 rollout | `endgame.mode=rollout`，4 rollouts/2 候选 | rollout/4/2 | 采纳 +0.039（+0.005~+0.078） |
  | P4 杠完整续行 | `kong.full_continuation` | true | 采纳 +0.256（+0.195~+0.321） |
  | P5 一摸 lookahead | `lookahead.enabled` | false | 拒绝 +0.059（-0.074~+0.213），p95 40.7ms |
  | P6 竞速感知 | `race.enabled` | false | 拒绝（负）-0.116（-0.206~-0.034） |
  | P7 候选宽度 | `budget.top_candidates=10` | 8 | 拒绝 +0.029（-0.036~+0.089） |
  | P7 威胁权重 | `threat_discard_weight=0.015`、`threat_wall_weight=0.10` | 0 / 0 | 拒绝 -0.002（-0.051~+0.049） |
  | P7 尾盘加宽 | `endgame.rollouts=16`、候选 3 | 4 / 2 | 拒绝 +0.014（-0.045~+0.069） |
  | P7 组合 | 上述三项叠加 | — | 拒绝 +0.047（-0.048~+0.137） |
  | P8 定缺采样 | `enable_dingque_mc`、`dingque_samples=48` | false / 24 | 拒绝 -0.042（-0.213~+0.129），p95 357ms |
  | P8 尾盘碰杠 | `endgame.simulate_claims`、16 rollouts/3 候选 | false / 4/2 | 拒绝 -0.002（-0.060~+0.061） |
  | P8 危险读牌 | `danger.suji_penalty=0.4`、`visible_wall_penalty=0.3`、`progress_weight=1.0` | 0 / 0 / 0 | 拒绝 +0.042（-0.072~+0.204） |
  | P8 条件危险模型 | `danger.sampling=conditioned`，同牌 0.5 / 同花色 0.3 / 副露花色 +0.5，叠加三项读牌 | uniform / 0 | 拒绝 -0.042（-0.219~+0.131），4M 独立 held-out |

  其余门（`danger.sampling=conditioned`、`kong.conditioned_replacement/post_kong_danger/exact_rob`、`claim.rebuild_post_claim`、`lookahead`、`race`、`pimc`）默认关闭；开发网格中的负面组合（如 p2 条件采样、p4 单门除 full_continuation 外均 ≤0 或无效应）不进入生产。P7 三项在 300-seed 网格上曾显示 +0.09~+0.23 的小幅正信号，2000-seed held-out 全部回落到 0 附近，按选择偏差处理，不进入生产。P8 四项（尾盘碰杠模拟、危险筋/壁/巡目读牌、conditioned 危险采样、定缺 48 采样）已实现并保留运行时开关，2000-seed held-out 均未过门（conditioned+读牌组合在 4M 的独立 held-out 上复测），默认保持关闭。
- 最终 held-out 强度（2000 个全新 seed、10000 局、零故障，组合候选 vs 冻结 `balanced-v2`）：每手每座均分 **+0.365**（+0.154~+0.544），综合分 +0.348（+0.126~+0.534），决策 p95 16.3ms（基线 16.0ms）。稳健性池：对冻结 efficiency **+0.629**（+0.395~+0.862），对 mechanical **+7.086**（+6.702~+7.501），对 `efficiency,production,mechanical,efficiency` 联赛 **+2.716**（+2.469~+2.965）。
- 当前生产参数为 `DefaultConfig()`（`balanced-v3`）：在 `balanced-v2` 上按上述规则采纳 P1 番潜力、P3 尾盘 rollout（4/2）与 P4 杠完整续行；三只机器人仍共用这一份配置。P7、P8 未采纳任何策略参数，生产配置只把决策硬上限从 1200ms 放宽到 5000ms，采纳门槛按 p95 ≤ 500ms。
- 异构联赛基准（2000 个 held-out seed、零故障）：默认四座联赛从旧弱池 `efficiency,production,mechanical,efficiency` 换成 `production,aggressive,defensive,efficiency` 后，生产对联赛每手每座均分为 **+0.244**（+0.015~+0.439）；同一池上危险读牌 +0.205（-0.019~+0.422）、尾盘碰杠 +0.251（+0.027~+0.447），相对生产基线的点估计差分别为 -0.039、+0.007，均无改进迹象。旧池 +2.716 主要来自 mechanical 弱对手，新池把自博弈基准显著收紧。
- `cmd/bot-tune` 支持单参数扫描、多参数搜索、消融、h2h、单配置 eval 与稳健性验证：

  ```bash
  go run ./cmd/bot-tune -mode sweep  -train-seeds 200 -val-seeds 300 -workers 10 -out sweep.json
  go run ./cmd/bot-tune -mode search -val-seeds 300 -iterations 100 -workers 10 -out search.json
  go run ./cmd/bot-tune -mode ablate -val-seeds 300 -workers 10 -out ablate.json
  go run ./cmd/bot-tune -mode validate -test-seeds 400 -workers 10 -out final.json
  go run ./cmd/bot-tune -mode h2h -seeds 2000 -workers 10 -deterministic \
    -config-base production -config delta.json -opponents production -max-p95-ms 500 -out h2h.json
  go run ./cmd/bot-tune -mode eval -seeds 2000 -seed-offset 2000000 -workers 10 \
    -config-base production -config delta.json -opponents production -adopt -max-p95-ms 500 -out gate.json
  ```

  train/validation/test seed 严格分离，最终强度只看 held-out test。
- PIMC-lite（`pimc.go`）保留但默认关闭：早期 300 个 held-out test seed 的 1v3 对照中，即便把覆盖范围收窄到启发式同分候选（`tie_window`），每手仍比纯启发式少 0.89 分（95% CI -1.68~-0.18），决策 p95 107.7ms 对 21.0ms。尾盘有界 rollout（P3）复用其采样机制，但只在最后 6 张启用并被 held-out 采纳。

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
  service/bot              机器人决策引擎、安全采样与 PIMC
  service/bot/arena        无头对局与配对评测夹具
cmd/bot-tune/              CPU 调参/消融/验证命令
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
| GET | `/tables` | 牌桌摘要列表 |
| GET | `/system-bots` | 系统机器人档案列表 |
| POST | `/commands` | 牌桌命令，见下 |
| GET | `/view?tableId=&sinceSeq=&snapshot=&spectatorSeat=` | 当前/指定牌桌视图与增量事件 |
| GET | `/ledger` | 本人金币与 stint 记录 |
| GET | `/settlements?limit=` | 本人最近结算历史（默认 20、上限 100） |

命令通用字段为 `table_id`、`seq`、`kind`。`kind=3` 表示当前座位准备，`kind=11` 由轮到的座位提交掷骰，`kind=12` 以 `tiles` 提交三张同花色手牌。碰、杠、胡用 `kind=9`，过用 `kind=10`。在自己摸牌后跳过自摸或杠时，`window_id` 留空。完整字段和视图见 [HTTP 协议](docs/protocol.md)。

`suit`：1 万、2 条、3 筒；`rank`：1–9。`claim_kind`：1 碰、2 直杠、3 胡、5 暗杠、6 补杠。自己回合的自摸/暗杠/补杠也走 kind 9，`window_id` 留空。`view_seq` 在出牌、鸣牌、过牌时校验；鸣牌/过牌还要求 `window_id` 与当前窗口一致。视图返回 `next_command_seq`，客户端应使用该值作为下一条命令的 `seq`。

定缺确认事件（kind=22）只对本人提供具体花色，定缺结束事件（kind=23）以 `suits` 按座位公布四家花色。发牌和摸牌事件只对本人可见，因此不同观察者收到的事件序号可能有空洞。事件枚举和载荷见 [HTTP 协议](docs/protocol.md)。

操作选项只发给有权且尚未响应的玩家。明确请求指定牌桌的观战视角时，未入座的观察者可以读取该席位的手牌，但没有操作权限。进行中的牌局公开胡牌状态和胡牌张，胡牌者本人可见自己的番型和倍数，`scoreboard` 只汇总公开杠分。结算时亮出所有本手玩家的完整手牌和胡牌得分，点炮或抢杠胡的胡牌张附在 `revealed_tiles` 末尾。`settlement` 包含最终收支、番型、查叫和查花猪明细，`hand.players` 保留本手的原始玩家，即使有人在手后补位。`session_delta` 是本桌累计净分，`my_coins` 是本人已落库金币。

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
