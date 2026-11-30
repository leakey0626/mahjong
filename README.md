# 四川麻将 Web 后端

单进程多桌的四川麻将后端。支持四席准备、掷骰定庄和换三张，以及 108 张牌墙、定缺、摸打轮转、碰/杠/胡、一炮多响、抢杠、刮风下雨、番型结算、荒庄查大叫/查花猪、在座记账、系统机器人和真人打法提示。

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
- **打法提示**：真人是当前行动者时，Actor 复用同一个 `Engine` 在 250ms 预算内异步计算建议，只写进本人视图的 `hand.action_hint`，不发事件、不推进 `seq`。行动者、阶段、回合或鸣牌窗口一变即作废；超时、报错或校验不通过时不给建议。`Deps.HintDecider` 为 nil 时整个功能关闭。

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

- `Observation` 包含自己的手牌和换出牌，以及公开的弃牌历史、副露、定缺、手牌数和账本。机器人据此从不可见牌池采样。
- 换三张和定缺沿用异步调度和超时兜底。`enable_smart_exchange` 枚举合法的同花色三张组合，按采样换回后的牌形和清缺成本打分。`enable_shape_dingque` 在庄家和闲家的手牌上比较向听、有效进张和清缺成本。
- 出牌结合向听、有效进张、番值和点炮危险。`enable_correct_seven_pairs` 让龙七对的一根在向听中计为两对。`enable_pattern_targets` 根据牌面剩余张数和摸牌机会评估清一色、碰碰胡、七对等路线。`enable_live_wait_value` 分别估计活张胡牌及查大叫的价值。
- `danger.sampling=informed` 根据对手已经清缺的证据、自己换出的牌和各席手牌数采样，包含已胡座位扣住的暗手牌。`danger.model=exact` 按所有可能胡牌的对手分别计入实际赔额。`danger.payout_scale` 用对手采样胡牌的番额放大危险（`1 + scale×log2(倍数)`），`danger.exact_wall_threshold` 在牌墙剩不超过该张数时改用精确赔额模型。
- 鸣牌和自摸默认先判断胡牌。配置 `win_policy` 后（`balanced-v10` 默认开启保守策略；v9 及更早默认关闭，可用 JSON overlay 开启）：立即胡的倍数不超过上限（点炮 `max_immediate_multiplier_ron`、自摸 `max_immediate_multiplier_self_draw`）、牌墙至少剩 `min_wall` 张，且同规则续行模拟显示升级路线净分明显更高时，机器人会放弃小胡。自摸按当下未胡的付款人数估值。墙太短、抢杠、续行超时或失败时一律直接胡。续行可额外枚举最多 `break_tenpai_candidates` 个拆听高番候选，`fan_aware_rollout` 让模拟中的自己保留高番路线，`min_upgrade_rate`、`use_lower_bound`、`min_edge` 控制保守门槛。
- 尾盘 rollout 用 `rule.Settle` 结算查大叫和查花猪。`endgame.action_ev` 可以在同批采样牌局上比较出牌、过牌、碰、直杠、暗杠和补杠，计入一炮多响、抢杠和杠后番。尾盘听牌比较按 `胡牌倍数 - endgame.danger_weight×危险度` 排序；权重为 0 时保持旧的高番优先顺序。决策失败时 Actor 优先执行合法胡牌，其余动作使用机械兜底。

强度评测与调参（纯 CPU，无深度学习/GPU）：

- `src/service/bot/arena` 默认用同一 seed 生成牌墙、庄家和换牌骰点，并轮转候选座位。`-opening legacy` 保留直接定缺的历史流程。`-replace-seats 0,1,2` 可固定替换三个座位，比较两组三机器人面对同一名高番对手时的战绩。报告含每手净分、各番数胡牌分布、5 番及以上赔付、放弃胡牌次数、下尾分位和决策延迟。
- `-session-hands 16` 把每手对局串成一场固定 16 手的场次：每手用版本化种子混合重新洗牌，庄家按上一手首位胡牌者轮转，候选/基线共享同一庄家路径。报告新增场次累计分、平均名次、第一/前二占比、场次分位数，并按手聚合胜率、平均胡番和赔付率；`-session-hands` 要求同时给 `-replace-seats`，`-seeds` 表示场次数。
- `high_fan_deal_in_loss` 统计每手每候选座因弃牌被胡 5 番及以上所付的分，含杠上炮。一炮多响按胡家分别计分。分组评测另有 `external_high_fan_deal_in_loss`，只统计付给未替换对手的部分。这两个指标均排除自摸和抢杠赔付，差值为负表示少赔。每个座位结果另含 `fan_sources`（各番型出现次数）和 `fan_source_fan`（各番型累计番值），汇总到报告后可区分平胡、七对、清一色、根等来源。
- `production` 对应当前生产快照（`balanced-v10`）。`balanced_v10`、`balanced_v9`、`balanced_v8`、`balanced_v7`、`balanced_v6`、`balanced_v5`、`balanced_v4`、`balanced_v3` 和 `balanced_v2` 可用于固定版本回放。可用独立的 `high_fan` 对手测试高番进攻，`human_like` 提供更接近真人的高番/小胡取舍风格，也可使用 `aggressive`、`defensive`、`efficiency`、`mechanical`、`configured:<path>` 或四座异构池。`-mode h2h` 的候选与对手默认都是 `production`；v10 切换后的默认组合是 v10 打自己，做版本对比时必须显式传 `-config-base balanced_v9` 和/或 `-opponents`。
- 评测方法（P0 加固）：
  - 每个基准配置的指纹由 golden 测试锁定。采纳新默认时一并更新 `DefaultConfig`、生产快照和指纹，保留历史快照。
  - 同牌同流：h2h 中候选与基线同 seed、同 `HandId`、同对手池键，逐局重建 decider；`-deterministic` 用固定预算替代墙钟 deadline，结果可复现。
  - 正式评测使用至少 2000 个独立 seed，按 seed 配对并聚类 bootstrap 95% CI。采纳条件为 `pairedMean > minEffect && clusterLow > 0 && seeds >= 2000 && faulted == 0 && p95 <= maxP95`，也可追加 `p99 <= maxP99`。
  - `Budget.DecisionLimitMS = 5000` 是算法硬上限（Actor 侧 5.5s 安全超时）。采纳门按 `-max-p95-ms 500` 控制算法决策 p95。`BotDelay` 的 0.5~2s 是与决策计算并行的拟人等待。它不计入算法门限，也不会截断决策。
- `balanced-v8` 启用 `endgame.mode=dict`。牌墙剩最后 6 张时，能听牌的弃牌选项优先比较最大番，随后比较出牌危险度。未听牌时优先选择危险度最低的牌。该选择直接使用 16 组暗手牌采样得到的危险度。

  调参约 167.3 万局。候选锁定后，与 `balanced_v7` 在 52 个互不重叠的种子区段上配对对照，共 552,000 个独立种子、1,176,000 局。深追主场四个对手座位各 48,000 个种子。95% 置信区间用 4,000 次按种子重采样估计。

  | 留出牌桌 | 独立种子 | 每手每座净分差（95% CI） |
  | --- | ---: | ---: |
  | 三机器人对原版深追高番 | 192,000 | **+0.0154**（+0.0100 到 +0.0210） |
  | 三机器人对新版深追高番 | 40,000 | +0.0007（−0.0108 到 +0.0119） |
  | 旧版快攻压力 | 64,000 | **+0.0276**（+0.0032 到 +0.0514） |
  | 三机器人对旧版 `high_fan` | 64,000 | **+0.0171**（+0.0094 到 +0.0250） |
  | 爆发快攻 | 32,000 | +0.0496（+0.0232 到 +0.0794） |
  | 双快攻 | 24,000 | +0.0668（+0.0378 到 +0.1030） |
  | 单机器人对三个 v7，轮换四座 | 24,000 | +0.0181（−0.0076 到 +0.0410） |
  | 三机器人对一个 v7 | 32,000 | +0.0101（+0.0009 到 +0.0197） |
  | 混合阵容 | 40,000 | +0.0135（−0.0093 到 +0.0363） |
  | 双防守 | 40,000 | −0.0086（−0.0370 到 +0.0170） |
  | 十类牌桌等权平均 | 552,000 | **+0.0210**（+0.0143 到 +0.0280） |

  原版深追主场直接付给对手的 5 番及以上点炮赔分从每手每座 0.18644 降至 0.18258，下降 2.1%（差 −0.00386，95% CI −0.00581 到 −0.00194）。同桌付给所有胡家的此类赔分从 0.51925 降至 0.51192。回归桌均未检出净分下降，双防守桌的点估计为负。留出对局均无故障或机械兜底。单 worker 墙钟测试在深追和旧版快攻的候选决策 p95 分别为 0.195 ms 和 0.195 ms。

  原版深追对手配置可保存为 `deep-high-v5.json`。配置为 `{"version":"balanced-v5","fan_weight":14,"fan_potential_weight":6,"fan_potential_max_shanten":4,"claim_margin":4,"defense_weight":0.7,"enable_shape_dingque":true}`。

- `balanced-v10` 为当前生产默认，目标是提高全番型（碰碰胡、七对/龙七对、清一色、金钩钓等）的出手频率，而不是只追清一色或平胡：
  - `enable_pattern_payout` 用真实番表 `rule.FanMultiplier` 的倍数凸性给路线计价，`pattern_payout_weight=1.75`；`pattern_payout_cap=8` 压住极端大牌，`pattern_payout_min_wall=24` 让高番追求集中在中前盘。路线权重 `pattern_triplet_weight=4.5`、`pattern_seven_pairs_weight=1.55`、`pattern_jingou_weight=1`、`pattern_flush_weight=1.45`。
  - `enable_suit_supply` 用对手已声明缺门估计花色供给，`suit_supply_scale=1`、`suit_supply_cap=1.6`；供给只放大非听牌的进攻进张和清一色路线时钟，不重复计入已有的听牌释放和危险模型。
  - 路线型碰牌奖励 `claim.pattern_pong_bonus=4`；碰牌会摧毁七对时不给奖励。`win_policy` 开启保守的小胡取舍（`min_wall=18`、点炮只拒 ×1、自摸只拒 ×2、`min_upgrade_multiple=2`、`min_upgrade_rate=0.125`）。
  - 开发 offset 7300000/7400000 做路线、cap、min-wall 和 win-policy 消融；最终配置在未参与调参的 held-out offset 9500000/9600000 完成 2000 场×16 手复验：每手每座净分差为 −0.011 / −0.002，95% CI 分别为 [−0.107, +0.085] / [−0.094, +0.092]（场次分差 −0.180 / −0.026）；`high_fan_deal_in_loss` 差 +0.025 / +0.045（≤ +0.05 护栏）；`deal_in_diff` +0.0006 / +0.0001；平均胡番 2.580/2.569（v9 2.495/2.495），5 番及以上胡牌率 4.72%/4.70%（v9 4.05%/3.99%）；番型出现次数相对 v9：碰碰胡系（含清对）+36%/+32%、七对系（含龙七对/清七对/清龙七对）+8%/+10%、清一色系（含清对/清七对/清龙七对）+34%/+33%、金钩钓 +238%/+200%。
  - 平胡占比仅下降约 3%，七对系和平均胡番没有达到调参前设想的 +25%/+0.15；把 `pattern_payout_cap` 调到 10 可把七对系提高到约 +18%、清一色系约 +41%、平均胡番约 +0.10，但 held-out `high_fan_deal_in_loss` 会升到约 +0.11、突破尾部护栏，因此默认保留 cap 8。需要更激进的大牌率时用 JSON overlay `{"pattern_payout_cap":10}` 单独评测，不要直接改生产默认。
  - 确定性决策 p95/p99 0.3/0.9ms；非确定性 200 场抽查 p95 0.41ms、p99 1.11ms，零故障。`balanced-v10` 快照和指纹已锁定；回滚时把 `FrozenProductionConfig` 指回 `FrozenBalancedV9Config` 并恢复 v9 的 `DefaultConfig`，保留 v10 快照用于复现。
- `balanced-v9` 是 v10 之前的生产默认，目标是压低“被少数大牌反超”的尾部损失：保留 v8 的 `fan_weight=4`、`fan_potential_weight=4`、`claim_margin=2`，启用赔额感知危险 `danger.payout_scale=0.5`、`danger.exact_wall_threshold=16`、`danger.exact_scale=2`；`win_policy` 默认关闭，`endgame.danger_weight=0`。`balanced-v8` 快照与指纹保留用于回滚；`human_like` 作为真人风格对手（更保守的小胡取舍、较低赔额权重）参与 16 手场次评测。

  v9 生产候选（赔额危险、`win_policy` 关闭）在 held-out offset 9300000/9400000 完成 2000 场×16 手门禁，`Adopt=false`：均值未超过 +0.05 且 CI 下界 ≤0。`win_policy` 的 2000 场消融在开发 offset 5000000 进行，所有变体相对 v8 回退：激进 −2.12/−2.38、保守 −2.35/−2.61、最小（只跳过 1 番）−0.14/−0.40；因此生产默认不启用小胡取舍，`win_policy` 代码、调参参数和测试保留，可通过 overlay 开启后重新评测。提高番权重的消融也没有收益：`fan_weight=6` 平均胡番仅 2.51→2.61，场次净分 +0.09/−0.18；`endgame.danger_weight` 在真实对局中几乎不触发（权重 5 时 2000 场仅 −0.01），默认置 0。

  赔额感知危险在 human_like 桌把场次分标准差 97.5→77.7、P05 −148→−116、P01 −233→−192；均值 −0.85（95% CI −2.50 到 +0.82，未过采纳门但第一率 −0.49pp、平均名次 +0.0005 在护栏内）。混合桌均值 −0.07（−0.45 到 +0.32），尾部与 v8 持平。门禁无故障、无机械兜底；确定性 p95 0.3ms、p99 0.7ms，非确定性 200 场子集 p95 0.4ms、p99 0.8ms。

  | 候选（2000 场×16 手） | 留出牌桌 | 场次净分差/场·座（95% CI） | 场次分 P05 | 场次分标准差 | 第一率 | 平均名次 |
  | --- | --- | ---: | ---: | ---: | ---: | ---: |
  | 赔额危险 v9 | v8×3 + human_like | −0.067（−0.448 到 +0.316） | −118（v8 −118） | 80.1（v8 79.5） | 24.06%（v8 24.24%） | 2.489（v8 2.486） |
  | 赔额危险 v9 | human_like×4 | −0.845（−2.496 到 +0.820） | −116（v8 −148） | 77.7（v8 97.5） | 24.03%（v8 24.52%） | 2.497（v8 2.498） |

  调参 offset 5000000 的 2000 场消融：激进 WinPolicy −2.12/−2.38、保守 −2.35/−2.61、最小 −0.14/−0.40、仅赔额危险 +0.10/−0.16；`payout_scale` 0.5/1.0 与精确尾盘危险均落在噪声内，取 0.5 + 墙 16。
- `balanced-v7` 将听牌估值改为按活张和剩余摸牌机会计算，启用 `race.meld_pressure_discount=0.5`，按仍在打牌的对手副露进度降低未成形高番路线的估值。碰牌每跳过一个未胡对手的摸牌机会，增加 `claim.skipped_draw_weight=0.75` 的估值，次数以剩余牌墙为上限。

  本轮完成 3,139,776 局。锁定候选后，用 40 个新种子区段与冻结的 `balanced_v6` 做真实换三张对照。快攻主场覆盖四座和两种对手顺序，三机器人对旧版高番覆盖四个对手座位。

  | 留出牌桌 | 独立种子 | 每手每座净分差（95% CI） |
  | --- | ---: | ---: |
  | 快攻压力 | 120,000 | **+0.111**（+0.046 到 +0.172） |
  | 三机器人对旧版 `high_fan` | 96,000 | **+0.044**（+0.015 到 +0.072） |
  | 爆发快攻 | 48,000 | +0.133（+0.032 到 +0.232） |
  | 三机器人对深追高番 | 48,000 | +0.022（−0.023 到 +0.067） |
  | 单机器人对三个 v6，轮换四座 | 40,000 | +0.170（+0.120 到 +0.220） |
  | 三机器人对一个 v6 | 40,000 | +0.066（+0.017 到 +0.116） |
  | 混合阵容 | 64,000 | +0.168（+0.080 到 +0.254） |
  | 双防守 | 56,000 | +0.205（+0.112 到 +0.293） |
  | 八类牌桌等权平均 | 512,000 | **+0.115**（+0.091 到 +0.139） |

  114.4 万局留出对局均无兜底。快攻主场胡牌率从 69.53% 升至 71.76%，每百座手点炮次数从 43.36 降至 42.44。对旧版高番时，每手每座的 5 番及以上赔付从 1.752 降至 1.727 分，胡牌率从 68.83% 升至 70.43%。单 worker 墙钟测试的决策 p95 在两个主场景分别为 0.25ms 和 0.23ms。

- `balanced-v6` 启用牌形定缺，将智能换三张采样从 8 增至 16，`fan_weight` 从 10 调至 4，`fan_potential_max_shanten` 从 2 扩至 4。本轮调参和留出评测共完成 1,620,288 局。锁定一个候选后，使用 16 个新种子区段对照冻结的 `balanced_v5`。

  | 留出牌桌 | 独立种子 | 每手每座净分差（95% CI） |
  | --- | ---: | ---: |
  | 单候选对三个 v5，轮换四座 | 24,000 | **+0.169**（+0.085 到 +0.251） |
  | 三候选对一个 v5 | 32,000 | +0.063（−0.015 到 +0.141） |
  | 三候选对旧版 `high_fan` | 32,000 | +0.003（−0.065 到 +0.072） |
  | 三候选对基于 v5 的深追高番对手 | 32,000 | +0.073（−0.007 到 +0.151） |
  | 单候选对快攻、防守、深追高番的混合阵容 | 32,000 | **+0.211**（+0.051 到 +0.363） |
  | 快攻压力 | 20,000 | −0.035（−0.205 到 +0.140） |
  | 双防守 | 20,000 | +0.043（−0.140 到 +0.227） |
  | 七类牌桌等权平均 | 192,000 | **+0.075**（+0.028 到 +0.121） |

  45.6 万局留出对局均无兜底。各牌桌分别按种子配对重采样后取等权平均，双侧各截尾 1% 时净分差为 +0.046。留出样本的 5 番及以上胡牌由 17,284 次增至 17,982 次，胡牌率从 68.97% 降至 68.53%。独立单 worker 墙钟测试的决策 p95 为 0.22ms，换三张 p95 为 0.40ms。有效进张按候选摸牌增量更新花色向听，危险评估复用样本手牌计数。相同 1,024 局交替重放的逐种子结果一致，用户态 CPU 时间平均从 5.54 秒降至 4.23 秒。

- `balanced-v5` 默认启用智能换三张，并将 `fan_weight` 从 4 提至 10，`fan_potential_weight` 从 1 提至 4。对照均为冻结的 `balanced_v4`，使用真实换三张开局，分差为每手每机器人净分。

  | 牌桌 | 独立种子 | 净分差（聚类 95% CI） |
  | --- | ---: | ---: |
  | 单机器人对三个 v4，轮换四座 | 6,000 | **+0.375**（+0.179 到 +0.571） |
  | 三机器人对 `high_fan`，首轮 | 12,000 | +0.130（−0.003 到 +0.265） |
  | 三机器人对 `high_fan`，独立复验 | 24,000 | **+0.112**（+0.015 到 +0.203） |
  | 单机器人对 `aggressive`、`defensive`、`high_fan`，首轮 | 8,000 | −0.212（−0.558 到 +0.136） |
  | 同一异构池，独立复验 | 10,000 | +0.738（+0.434 到 +1.058） |

  五组均无兜底。四座轮换的 5 番及以上胡牌由 690 次增至 933 次，胡牌率从 69.73% 降至 69.12%。三机器人复验的第 5 百分位从 −14 降至 −15。异构池的两批净分差波动较大。独立单 worker 的 512 种子墙钟测试中，决策 p95 为 0.32ms，p99 为 0.84ms，换三张 p95 为 0.32ms。向听改用等价的单花色动态规划和按需缓存，新旧算法重放相同 64 局的结算结果一致，运行时间从 1.22 秒降至 0.25 秒。
- `balanced-v4` 默认修正龙七对向听，并启用按活张和成牌距离估值的高番路线。三机器人对一名 `high_fan` 的 4000 个独立 seed 复验中，每手每机器人净分差为 **+0.115**（95% CI +0.004 到 +0.229）。机器人 5 番及以上胡牌由 303 次增至 360 次，决策 p95 为 19.7ms，零兜底。
- 三机器人对一名 `high_fan` 的 2000-seed 实验中，保守小胡取舍与高番路线组合的净分差为 +0.138（95% CI −0.018 到 +0.301）。常规小胡取舍把机器人 5% 分位从 −14 降至 −16。`win_policy`、智能换三张、牌形定缺、新危险模型和统一尾盘搜索均可独立评测。
- 将番值和番潜力权重分别提高到 5、1.5 的替代配置，在 2000 个异构对手池 seed 上净分差为 +0.184（95% CI +0.011 到 +0.402）。同一配置在 3000 个三机器人对高番对手的 seed 上净分差为 +0.022（−0.026 到 +0.074）。
- `balanced-v3` 历史评测从定缺开始。各实验使用 2000 个独立 seed，均分差为每手每座，括号内为聚类 95% CI。

  | 门 | 配置 | 当时默认 | held-out 结论 |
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
- `balanced-v3` 在 `balanced-v2` 上采纳 P1 番潜力、P3 尾盘 rollout（4/2）与 P4 杠完整续行。决策硬上限从 1200ms 放宽到 5000ms，采纳门槛使用 p95 ≤ 500ms。
- 异构联赛基准（2000 个 held-out seed、零故障）：默认四座联赛从旧弱池 `efficiency,production,mechanical,efficiency` 换成 `production,aggressive,defensive,efficiency` 后，生产对联赛每手每座均分为 **+0.244**（+0.015~+0.439）；同一池上危险读牌 +0.205（-0.019~+0.422）、尾盘碰杠 +0.251（+0.027~+0.447），相对生产基线的点估计差分别为 -0.039、+0.007，均无改进迹象。旧池 +2.716 主要来自 mechanical 弱对手，新池把自博弈基准显著收紧。
- `cmd/bot-tune` 支持单参数扫描、多参数搜索、消融、h2h、单配置 eval 与稳健性验证：

  ```bash
  go run ./cmd/bot-tune -mode sweep  -train-seeds 200 -val-seeds 300 -workers 10 -out sweep.json
  go run ./cmd/bot-tune -mode search -val-seeds 300 -iterations 100 -workers 10 -out search.json
  go run ./cmd/bot-tune -mode ablate -val-seeds 300 -workers 10 -out ablate.json
  go run ./cmd/bot-tune -mode validate -test-seeds 400 -workers 10 -out final.json
  go run ./cmd/bot-tune -mode eval -opening physical -seeds 16000 -seed-offset 600000000 \
    -config-base balanced_v8 -opponents configured:deep-high-v5.json,balanced_v7,balanced_v7,balanced_v7 \
    -replace-seats 1,2,3 -adopt -max-p95-ms 500 -dump-seed-diffs v8-deep.jsonl -out v8-deep.json
  go run ./cmd/bot-tune -mode eval -opening physical -seeds 12000 -seed-offset 213000000 \
    -config-base balanced_v7 -opponents balanced_v6,balanced_v6,balanced_v6,high_fan \
    -replace-seats 0,1,2 -adopt -max-p95-ms 500 -out v7-v6-high-fan.json
  go run ./cmd/bot-tune -mode eval -opening physical -seeds 12000 -seed-offset 51100000 \
    -config-base balanced_v6 -opponents balanced_v5 -adopt -max-p95-ms 500 -out v6-v5.json
  go run ./cmd/bot-tune -mode eval -opening physical -seeds 6000 -seed-offset 25100000 \
    -config-base balanced_v5 -opponents balanced_v4 -adopt -max-p95-ms 500 -out v5-v4.json
  go run ./cmd/bot-tune -mode eval -opening physical -seeds 24000 -seed-offset 27100000 \
    -config-base balanced_v5 -opponents balanced_v4,balanced_v4,balanced_v4,high_fan \
    -replace-seats 0,1,2 -adopt -max-p95-ms 500 -out v5-high-fan.json
  go run ./cmd/bot-tune -mode h2h -seeds 2000 -workers 10 -deterministic \
    -config-base balanced_v8 -config delta.json -opponents balanced_v8,balanced_v8,balanced_v8,production \
    -max-p95-ms 500 -out h2h.json
  go run ./cmd/bot-tune -mode eval -seeds 2000 -seed-offset 2000000 -workers 10 \
    -config-base production -config delta.json -opponents production -adopt -max-p95-ms 500 -out gate.json
  go run ./cmd/bot-tune -mode eval -opening physical -seeds 2000 -seed-offset 9300000 -session-hands 16 \
    -config-base balanced_v9 -opponents balanced_v8,balanced_v8,balanced_v8,human_like \
    -replace-seats 0,1,2 -deterministic -workers 8 -bootstrap seed -bootstrap-iterations 5000 \
    -adopt -min-effect 0.05 -dump-seed-diffs v9-session.jsonl -out v9-session.json
  go run ./cmd/bot-tune -mode eval -opening physical -seeds 2000 -seed-offset 6600000 \
    -config-base balanced_v3 -opponents balanced_v3,balanced_v3,balanced_v3,high_fan \
    -replace-seats 0,1,2 -candidate current=current.json -candidate challenger=challenger.json \
    -deterministic=false -adopt -max-p95-ms 500 -dump-seed-diffs paired.jsonl -out grouped.json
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
| GET | `/tables` | 大厅房间列表，包含入座状态及在座玩家的昵称与头像 |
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
- 会话 token 只存进程内（7 天 TTL），重启后需重新登录。

## 测试

```bash
go test ./... -count=1
go test ./... -race -count=1
```

测试仅使用标准库 `testing` 与手写 fake，不引入 mock 框架；牌墙、手牌、Actor、Manager、投影、登录与 HTTP 层均为纯内存测试，不依赖 MySQL。`src/manager/dal/mysqlstore/txn_integration_test.go` 是 opt-in 的 MySQL 集成测试：未设置 `MAHJONG_TEST_MYSQL_DSN` 时跳过。
