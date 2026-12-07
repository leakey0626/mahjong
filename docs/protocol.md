# 麻将后端 HTTP 协议

面向下一阶段前端开发。前后端只使用 HTTP 短轮询（与 tex 相同），**没有 WebSocket / SSE / 服务端推送**。

## 1. 连接与鉴权

- 后端路由无 `/api` 前缀：`GET /view`、`POST /commands` 等。
- 前端开发服务器按 tex-fe 的方式把 `/api/*` 同源代理到后端（去掉 `/api` 前缀），浏览器只访问同源，因此后端**未实现 CORS**；若将来前端独立域名部署，需要在网关或后端补 CORS。
- 注册、登录、健康检查免鉴权；其余端点必须带 token：`Authorization: Bearer <token>` 或 `X-Token: <token>`。token 缺省或失效返回 `10005`（HTTP 401）。

## 2. 统一响应信封

成功与业务失败都返回同一外层结构，`base_resp` 与 tex 对齐：

```json
{
  "base_resp": {"code": 0, "message": "success"},
  "view": {"...": "各端点自己的业务字段"}
}
```

失败示例（HTTP 200，业务拒绝）：

```json
{"base_resp": {"code": 20010, "message": "action not allowed"}}
```

`GET /healthz` 例外，直接返回 `{"status":"ok"}`（200）或 `{"status":"degraded","message":"MySQL health check is failing"}`（503）。

### HTTP 状态映射

| 业务码 | HTTP 状态 |
|---|---|
| 0 成功 | 200 |
| 10001 参数错误 | 400 |
| 10002 无权限 | 403 |
| 10003 请求取消 | 408 |
| 10004 记录不存在 | 404 |
| 10005 未登录 | 401 |
| 10006 已存在 | 409 |
| 10007 限流 | 429 |
| 2xxxx 牌桌业务拒绝 | 200 |
| 99999 内部错误 | 500 |

前端应以 `base_resp.code` 判断业务结果，HTTP 状态仅用于传输层与鉴权处理。

## 3. 错误码

| code | 默认 message | 场景 |
|---|---|---|
| 0 | success | 成功 |
| 10001 | param invalid | 请求体/查询参数不合法 |
| 10002 | permission denied | userId 与会话不一致、非 host 操作、非法用户 |
| 10003 | request canceled | 请求在 actor 排队/执行期间被取消或服务已停止 |
| 10004 | record not found | 记录不存在 |
| 10005 | unauthorized | token 缺失/失效、账号密码错误 |
| 10006 | already exists | 已在某桌入座/占位 |
| 10007 | too many requests | 登录/注册限流 |
| 20004 | seat not found | 座位不存在或为空 |
| 20005 | seat occupied | 座位已被占用 |
| 20006 | player not found | 玩家不在该桌 |
| 20007 | hand not found | 当前没有进行中的手牌 |
| 20008 | hand id mismatch | `hand_id` 与当前手牌不一致 |
| 20009 | not the acting player | 未轮到该玩家行动 |
| 20010 | action not allowed | 当前阶段不允许该操作；结算落库未完成时禁止开新局 |
| 20011 | stale sequence | 命令 `seq` 小于已处理序号 |
| 20012 | entry not allowed | 入座条件不满足（人满、牌桌进行中等） |
| 20013 | stale view | `view_seq` 落后于当前视图 |
| 20014 | stale bot version | 机器人版本过期 |
| 20015 | table not found | 牌桌不存在或已过 60 秒墓碑期 |
| 20016 | stale claim window | `window_id` 不是当前鸣牌窗口 |
| 99999 | internal error | 内部错误（含结算落库失败导致收桌失败） |

## 4. 枚举

| 枚举 | 值 |
|---|---|
| suit | 1 万、2 条、3 筒 |
| rank | 1–9 |
| table.status | 1 waiting、2 running |
| seat.status | 0 empty、1 active |
| hand.phase | 1 dingque、2 playing、3 claiming、4 ended、5 exchange |
| prehand.stage | 1 掷骰定庄、2 庄家掷骰定换牌方向、3 掷骰完成 |
| exchange_direction | 0 对家、1 下家（座位 +1）、2 上家（座位 +3） |
| hand 结束原因 | 1 牌墙摸完、2 收桌、3 三家胡 |
| claim_kind | 1 碰、2 直杠、3 胡、4 过、5 暗杠、6 补杠 |
| meld.kind | 1 碰、2 明杠、3 暗杠、4 补杠 |
| 积分项 kind | 1 直杠、2 补杠、3 暗杠、4 点炮胡、5 自摸、6 查大叫、7 查花猪 |
| 命令 kind | 1 入座、2 离座、3 准备、4 定缺、5 出牌、6 收桌、7 邀请机器人、8 请走机器人、9 鸣牌、10 过牌、11 掷骰、12 换三张、13 头像互动、14 观战预定机器人座位、15 随机填充机器人 |
| 事件 kind | 1 桌创建、2 入座、3 待离开、4 离座、5 收桌、6 host 转移、7 准备、8 头像互动；20 开手、21 发牌（私有）、22 定缺、23 定缺结束、24 摸牌（私有）、25 出牌、26 回合开始、27 手牌结束、28 结算落库完成、29 鸣牌窗口开始、30 鸣牌结果、31 副露形成、32 胡牌、33 掷骰、34 确认换牌、35 完成换牌 |

## 5. 端点

### GET /healthz

无鉴权。`{"status":"ok"}` HTTP 200；MySQL Ping 失败时 `{"status":"degraded","message":...}` HTTP 503。

### POST /register

请求：`{"nickname":"1-24 个字符","password":"6-64 字节","invite_code":"可选"}`。`mode` 字段保留但忽略。邀请码由服务端启动参数决定，非空时必须匹配。

响应：

```json
{"base_resp":{...},"user_id":1,"token":"...","avatar":"","view":{...}}
```

`view` 是登录时的快照视图（若本人已在某桌则返回该桌，否则返回大厅视图）。

### POST /login

请求：`{"nickname":"bob","password":"..."}`；也接受 `account` 作为 `nickname` 的别名（两者同时存在时以 `nickname` 为准）。`mode` 保留但忽略。

响应字段与注册相同，`avatar` 返回账号当前头像。

限流：每 IP 每分钟 60 次；每 IP+账号（小写）每分钟 10 次；注册每 IP 每分钟 20 次。超限返回 `10007`。

### POST /logout

需鉴权。响应只有 `base_resp`。

### GET /me/avatar

读取当前账号头像。响应为 `{base_resp, avatar}`，`avatar` 是头像编号字符串，空字符串表示使用默认头像。

### PUT /me/avatar

更换当前账号头像。请求体为 `{"avatar":0}`，支持整数 0–8。响应字段与读取接口相同。

### POST /tables

需鉴权。请求 `{"bot_count":0..3}`（字段及请求体可省略）。返回 `{base_resp, view}`，本人自动坐 0 号位。启用机器人时可预填机器人座位。各桌统一使用服务端固定时限。

### GET /tables

需鉴权。返回 `{base_resp, tables:[...]}`。`joinable` 表示牌桌当前可接受入座，`players` 按座位号列出所有占用席位及玩家资料。收桌中的牌桌从列表移除。

```json
{
  "table_id": "1", "status": 1, "phase": 0,
  "seat_count": 1, "human_count": 1, "bot_count": 0,
  "wall_remaining": 0, "host_seat": 0, "host_user_id": 7,
  "created_at": 1700000000, "joinable": true,
  "players": [{"seat_index": 0, "user_id": 7, "nickname": "小明", "avatar": "2", "is_bot": false}]
}
```

### GET /system-bots

需鉴权。返回九只系统机器人档案，供房间内选择。`tier` 为 `S`、`A` 或 `B`。以下为单条档案示例。

```json
{"base_resp":{"code":0,"message":"success"},"bots":[{"bot_id":1,"user_id":1000000000001,"name":"团子","avatar":"golden-dog","tier":"S"}]}
```

机器人账号不使用 `users` 表，`user_id = 1000000000000 + bot_id`。机器人入座时创建 `stints` 行，每手结算与真人一样写入 `hand_settlements` 并累加 `player_resources.coins`。

### GET /leaderboard

需鉴权。返回金币为正的前五名，真人与机器人一起按金币降序排名（同分按 `user_id` 升序）：

```json
{"base_resp":{...},"entries":[{"rank":1,"user_id":1000000000002,"nickname":"猫咪","avatar":"telescope-cat","is_bot":true,"score":120}]}
```

排行榜在每手结算落库后随查询实时变化。

### POST /commands

需鉴权。请求：

```json
{
  "table_id": "可选，kind=1/14 必填",
  "seq": 3,
  "kind": 5,
  "seat_index": 2,
  "hand_id": "h1",
  "dingque_suit": 1,
  "tile": {"suit": 1, "rank": 2},
  "view_seq": 9,
  "bot_id": 1,
  "bot_user_id": 1000000000001,
  "claim_kind": 3,
  "from_seat": 2,
  "window_id": "h1-1-1",
  "tiles": [{"suit":1,"rank":2},{"suit":1,"rank":3},{"suit":1,"rank":7}]
}
```

按 kind 读取各自字段，其余忽略：

| kind | 名称 | 必填 | 可选/说明 |
|---|---|---|---|
| 1 | 入座 | `table_id` | `seat_index`（省略则选第一个空位）；一人只能在一桌 |
| 2 | 离座 | — | 手内离座转 `pending_leave`，本手结束释放 |
| 3 | 准备 | — | 入座真人在等待或结算后使用。四席准备完成才进入掷骰，机器人自动准备 |
| 4 | 定缺 | `dingque_suit` | `hand_id` |
| 5 | 出牌 | `tile` | `hand_id`、`view_seq` |
| 6 | 收桌 | — | 仅 host；进行中的手会按“收桌”结算 |
| 7 | 邀请机器人 | `bot_id` | 在座且未待离开的真人可邀请，机器人随机入空位，同一只只能占一个座位 |
| 8 | 请走机器人 | `bot_user_id` 或 `seat_index` | 在座且未待离开的真人可请走。`bot_user_id` 填机器人 `user_id`，优先于旧客户端的 `seat_index` |
| 9 | 鸣牌 | `tile`、`claim_kind` | `hand_id`、`window_id`（响应鸣牌窗口时必填）、`view_seq`、`from_seat`（-1 表示自摸/暗杠/补杠） |
| 10 | 过牌 | `hand_id`、`view_seq` | 响应鸣牌窗口时携带 `window_id`。自己回合放弃自摸和杠时留空，仍处于原出牌回合 |
| 11 | 掷骰 | `hand_id`、`view_seq` | 使用 `prehand.hand_id`。只能由 `rolling_seat` 提交，骰点由服务端产生 |
| 12 | 换三张 | `hand_id`、`view_seq`、`tiles` | 提交同花色的三张手牌。重复牌面按实际持有的张数校验 |
| 13 | 头像互动 | `interaction_kind` | `target_user_id`（送蛋/花时必填） |
| 14 | 观战预定机器人座位 | `table_id` | `bot_user_id` 或 `seat_index`。未入座的观战者可预定一只机器人，机器人本手结束后离场、本人自动入座；同一座位只有第一个预定成功，后续请求返回 `20005`（message `seat is reserved`） |
| 15 | 随机填充机器人 | — | 在座且未待离开的真人可用，随机选择不重复的机器人填满所有空位 |

自己回合的自摸/暗杠/补杠同样走 kind 9，`window_id` 留空。`claim_kind=4`（过）请使用 kind 10。

邀请机器人需要有空位，机器人从下一手开始参打。参加本手的机器人被请走时，座位标记 `pending_leave`，机器人继续打完本手并在结算后离开。两手之间请走立即释放座位，离场后可再次邀请。每手需要四席就绪才能开局。

响应：

```json
{"base_resp":{...},"result":{"seq":3,"accepted":true,"table_id":"t1","hand_id":"h1","view":{...}}}
```

被拒绝的命令若服务端已经产生新视图，`result` 仍会返回且含 `view`；无新视图时 `result` 省略。客户端应始终以 `result.view`（若有）或下一次轮询覆盖本地状态。

### GET /view

需鉴权。查询参数：

| 参数 | 说明 |
|---|---|
| `tableId` / `table_id` | 可选；省略时按 token 用户当前所在桌 |
| `sinceSeq` / `since_seq` | 可选，默认 0；只返回该序号之后的事件 |
| `snapshot` | 可选，`1`/`true` 表示返回全量状态、`events` 为空 |
| `userId` | 可选；省略用会话用户，存在但不一致返回 `10002` |

响应 `{base_resp, view}`。

### 观战、掷骰和头像互动

- 数字桌号从 1 递增，同一数据库重启后续号。重启前的牌桌会失效。
- `GET /view` 可附 `spectatorSeat=auto` 或座位号 `0–3`。`auto` 和已空出的座位会随机选一个在座玩家。观战端用返回的 `spectator_seat_index` 继续轮询以锁定视角，切换时传入目标座位。`hand.my_tiles` 提供当前视角的手牌。操作选项、操作倒计时和换牌明细仅属于在座本人。
- 掷骰时 `prehand.rolling` 表示骰子正在转动。`animation_remaining_ms` 是当前转动或结果停留的剩余毫秒数。收桌期间视图可带 `table_closing`，完成后返回 `table_ended`。
- `POST /commands` 的 `kind=13` 接收 `interaction_kind`。快捷回复用 `greet`、`thanks`、`goodbye`、`praise`、`wow`、`mistake`、`advice`、`criticism` 或 `threat`。砸蛋和送花用 `egg` 或 `flower`，并提供另一座位玩家的 `target_user_id`。两种礼物可连续发送，没有冷却。
- 互动通过 `kind=8` 事件发给桌内观察者，保留 4 秒。载荷包括 `interaction_kind`、`source_user_id`、`target_user_id` 和 `occurred_at_ms`，快捷回复另带 `text`。

### GET /ledger

需鉴权。可选 `userId`（校验规则同 `/view`）。

```json
{
  "base_resp": {...},
  "resource": 250,
  "stints": [{
    "id": "s1", "table_id": "t1", "seat_index": 2,
    "entry": 0, "exit_resources": -30,
    "start_time": 1700, "end_time": 0
  }]
}
```

`resource` 是当前金币，每手结算落库后立即变化。`exit_resources` 是这段在座期间的累计净分（每手累加，可为负；stint 未关闭时也实时反映）。

### GET /settlements

需鉴权，仅返回本人。可选 `limit`，默认 20、上限 100；非正整数返回 `10001`。按 `create_time` 倒序。

```json
{
  "base_resp": {...},
  "settlements": [{
    "hand_id": "h1", "table_id": "t1", "stint_id": "s1",
    "seat_index": 2, "delta_coins": -30, "end_reason": 1,
    "won": false, "fan_total": 0, "multiplier": 1, "hua_zhu": false,
    "create_time": 1700000000
  }]
}
```

## 6. 命令序号与幂等

- 客户端一律用最近一次视图的 `next_command_seq` 作为下一条命令的 `seq`。
- 相同 `seq` 重放会返回上次结果（幂等）；`seq` 小于已处理值时返回 `20011`；乱序/跳跃同样拒绝。
- **失败的命令同样消费序号**：被拒绝后必须刷新视图，用新的 `next_command_seq` 重试，不能复用一个旧 seq。
- 每个用户每桌独立序号；离座后重置，重新入座从 1 开始。
- `view_seq`：出牌、鸣牌、过牌时校验，低于服务端当前事件序号返回 `20013`，防止基于过期视图操作。
- `window_id`：鸣牌/过牌必须与当前鸣牌窗口一致，否则返回 `20016`。

## 7. 视图语义

`view` 是**按观察者过滤**的牌桌快照：

| 字段 | 说明 |
|---|---|
| `seq` | 当前事件序号；用作下一次 `sinceSeq` |
| `next_command_seq` | 下一条命令应使用的 `seq` |
| `server_time` | 服务端 Unix 秒 |
| `table_id` | 牌桌 ID；大厅视图为空字符串 |
| `status` / `phase` | 桌状态 / 当前手牌阶段 |
| `host_seat` / `host_user_id` | 桌主；无主时为 -1 / 0 |
| `my_seat` | 本人座位；旁观或大厅为 -1 |
| `seats[4]` | 座位公开信息：`seat_index,user_id,nickname,avatar,is_bot,pending_leave,ready,status,dingque_suit,has_dingque,session_delta` |
| `hand` | 进行中或刚结束的手牌；等待中为 null |
| `prehand` | 正在准备或已发牌手的公开掷骰状态。不存在时省略 |
| `table_ended` | 牌桌已关闭 |
| `config` | 建桌时快照的超时配置 |
| `my_coins` | 本人金币；仅本人且已产生过落库结算时出现（`omitempty`） |
| `events` | `sinceSeq` 之后、对本人可见的事件（见下） |

- `session_delta`：该座位在本桌的累计净分（含机器人，公开，可负）。
- `hand.scoreboard` 在本手进行中只汇总公开杠分，结算后显示本手净分。`seats[].session_delta` 是本桌累计净分。
- `hand.settlement` 是本手最终结算，含每人 `delta_coins`、番型明细、查叫和查花猪明细。点炮胡的 `items[]` 含 `counterparty_seat`，收分时指点炮者，付分时指胡牌者。结算详情使用 `hand.players` 中的本手玩家，即使本手结束后座位已经换人。
- 私有事件（21 发牌、24 摸牌）只发给事件发生时的持牌账号。补位玩家不能读取前任的私有事件，因此不同观察者的 `events` 序号可能有空洞。
- `snapshot=1` 或 `sinceSeq >= view.seq` 时 `events` 为空数组。

`hand` 中的可见性规则：

- `turn_options`、对应的 `turn_options_deadline` 和出牌 `deadline` 只对当前行动者可见。自摸和杠选项在回合开始后 30 秒过期，出牌仍按开始后 60 秒的期限执行。回合开始事件只附带本人出牌时限。
- `claim_window` 公开来源和牌面。只有能鸣牌且尚未响应的玩家会收到 `options` 和非零 `deadline`。`responded` 和 `my_response` 为本人视角。鸣牌开始事件的 `deadline` 对所有观察者为 0。
- 换三张期间 `exchange_deadline` 给出截止时间，`players[].has_exchanged` 标记各席是否提交。只有本人视图包含 `my_exchange_tiles` 和 `my_received_tiles`，换入牌在四席全部提交后同时生效。
- 定缺期间 `has_dingque` 公开，`dingque_suit` 只对选牌者本人可见。对其他人，事件 22 的 `suit` 为 `-1`。四席定缺全部完成后，事件 23 的 `suits` 按绝对座位顺序公布四席的花色，快照也同步公开。
- `melds`、`is_won` 和 `wins` 中的胡牌张、`self_draw`、`from_seat` 公开。本手进行时，其他玩家的 `wins` 和 `HuDeclared` 事件不带实际番型、总番或倍数，`wins` 也不提供付款座位。本手结束后提供完整结算。
- `revealed_tiles` 在本手结算后填充。点炮胡和抢杠胡的胡牌张追加在本人的亮牌末尾，自摸牌已经在手牌里。开始下一手掷骰时，旧手的结算仍可用，旧手的牌面从视图清除。
- 牌墙摸尽后，最后一次弃牌只允许胡。无人胡时直接进入荒庄结算。
- `my_tiles` / `my_drawn_tile` 只含本人手牌。
- `hand.action_hint` 只出现在可行动真人的视图。`task` 为 1 定缺、2 出牌/自摸/杠、3 鸣牌、4 换三张，分别携带 `suit`、`tile` 与 `claim_kind`、`tiles`。鸣牌还带 `window_id`，`turn_seq` 为计算时的回合号。提示直接由 S 级机器人共用的 `mahjong-s-big-hand-second-draw-payers` 引擎在 250ms 预算内算出。行动者、阶段、回合或鸣牌窗口变化后，提示立即失效。超时、报错或非法时省略提示。提示不产生事件、不推进 `seq`，采纳仍按普通命令校验执行。

`prehand` 包含 `hand_id`、`stage`、`dealer_seat`、`rolling_seat`、`round`、`deadline`、`rolls` 和完成后才有的 `exchange_direction`。每条 `rolls` 记录包含 `seat_index`、`stage`、`round`、`dice`。当它的 `hand_id` 与 `hand.hand_id` 不同或当前没有 `hand` 时，表示新一手尚未发牌，上一手结算仍可查。第一手同分重掷轮次从 1 递增，换牌掷骰用轮次 0。

换牌方向由两颗骰子的总点数决定。1、3、7、11 与对家互换（`exchange_direction=0`），2、6、10 顺时针给右家（`1`），4、8、12 逆时针给左家（`2`）。总数为 5 或 9 时，本次点数仍追加到 `rolls`，保持换牌掷骰阶段和原庄家，重置 15 秒期限，待庄家再掷两颗骰子。成功确定换牌方向的那一组骰子共同用于开牌墙。

准备阶段等四席确认，无倒计时。每次掷骰 15 秒，换三张 60 秒，定缺 30 秒，每次出牌 60 秒，鸣牌确认 30 秒。各桌使用同一组固定时限，`view.config` 内的时长为只读。掷骰、换牌、定缺、出牌超时由服务端代办，鸣牌超时按过处理。

### 大厅视图

不在任何牌桌且未指定 `table_id` 时返回大厅视图：`table_id=""`、`seq=0`、`next_command_seq=1`、`my_seat=-1`、4 个空座位、`events=[]`。

### 收桌与最终视图（60 秒墓碑）

- 收桌后，**只带 `userId` 不带 `table_id`** 的轮询返回大厅。
- 携带**原 `table_id`** 且本人曾在该桌时，在收桌后 60 秒内返回最终视图：保留座位与 `hand.settlement`、`table_ended=true`；`sinceSeq >= view.seq` 时事件为空。
- 其他用户请求已收桌的 `table_id` 会拿到中性墓碑视图（空座位、`my_seat=-1`、`table_ended=true`）；60 秒后统一返回 `20015`。

## 8. 轮询循环（与 tex-fe 对齐）

1. 登录后展示 `GET /tables` 返回的房间列表。开桌用 `POST /tables`，从列表加入用 `kind=1`，观战用指定桌号和 `spectatorSeat=auto` 请求视图。
2. 桌内用 `GET /view?tableId=<桌号>&sinceSeq=<上次 view.seq>` 轮询。观战时附上当前视角的座位号。
3. 成功则用新视图整体覆盖本地状态，并更新 `sinceSeq`。
4. 若 `view.seq < sinceSeq`（服务端重启/换桌）或请求持续失败后恢复，用 `sinceSeq=0` 或 `snapshot=1` 全量重建。
5. 命令：`POST /commands`，`seq = view.next_command_seq`；无论成功失败，随后立即请求一次 `/view`（`result.view` 可作为即时覆盖）。
6. 最后一位真人离座后自动收桌。观战端收到 `table_ended=true` 或 `20015` 时回到大厅，入座玩家仍可使用最终视图展示结算。

## 9. 结算与积分

- **每手立即落库**：一手结束后，所有在座玩家（含机器人）的 `delta_coins`（可负）写入 `hand_settlements`，同时累加 `player_resources.coins` 与 `stints.exit_resources`。
- **机器人复用用户表记账**：机器人入座时创建 `stints` 行，身份仍来自 `system_bots`，不写 `users`；其金币与真人一起通过 `GET /leaderboard` 排名。
- 主键 `(hand_id, user_id)`，重复写入幂等，网络/DB 重试不会重复扣分。
- 落库失败时：本手展示不受影响，但服务端每 5 秒重试，并在成功前**拒绝开新局**（`20010`，message `settlement is being persisted`）；收桌也会失败封闭（`99999`），绝不丢结算。
- 事件 27 `HandEnded` 携带结算明细；DB 写入成功后追加事件 28 `HandSettled`（同一结算）。
- 视图 `my_coins`、`/ledger` 的 `resource` 反映已落库余额；`/settlements` 提供逐手历史。
