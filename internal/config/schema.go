package config

// FieldSchema describes one editable profile field. It is the single source of
// truth for labels, help text, grouping, input types, bounds and defaults used
// by the console (GET /api/config/schema), the CLI and the public docs.
// Types: "text", "password", "textarea", "number", "select", "switch",
// "tags" and "item_ids" (custom component picker).
type FieldSchema struct {
	Key       string        `json:"key"`
	Label     string        `json:"label"`
	Group     string        `json:"group"`
	Type      string        `json:"type"`
	Options   []FieldOption `json:"options,omitempty"`
	Min       *int          `json:"min,omitempty"`
	Max       *int          `json:"max,omitempty"`
	MaxLength int           `json:"max_length,omitempty"`
	Default   any           `json:"default,omitempty"`
	Help      string        `json:"help,omitempty"`
	Advanced  bool          `json:"advanced,omitempty"`
	Required  bool          `json:"required,omitempty"`
	// Numeric marks a "select" whose option values are integers (e.g. "0",
	// "1", "2") so the console stores them as numbers in the config JSON.
	Numeric bool `json:"numeric,omitempty"`
}

// FieldOption is one choice of a "select" or "tags" field.
type FieldOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// GroupSchema names one editor tab/group.
type GroupSchema struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// TemplateSchema is a preset that fills a set of profile fields.
type TemplateSchema struct {
	Key         string         `json:"key"`
	Label       string         `json:"label"`
	Description string         `json:"description"`
	Values      map[string]any `json:"values"`
}

// Schema is the profile editor schema exposed to the console.
type Schema struct {
	Version   int              `json:"version"`
	Groups    []GroupSchema    `json:"groups"`
	Fields    []FieldSchema    `json:"fields"`
	Templates []TemplateSchema `json:"templates"`
}

func intRange(min, max int) (*int, *int) {
	lo, hi := min, max
	return &lo, &hi
}

func intPtr(value int) *int { return &value }

// ProfileSchema returns the profile editor schema. Bounds mirror
// Profile.Validate so the console can validate before saving; the server
// still validates every write.
func ProfileSchema() Schema {
	return Schema{
		Version: 1,
		Groups: []GroupSchema{
			{Key: "connection", Label: "连接"},
			{Key: "room", Label: "房间"},
			{Key: "packs", Label: "资源包"},
			{Key: "limbo", Label: "提示页面"},
		},
		Fields: profileFieldSchemas(),
		Templates: []TemplateSchema{
			{
				Key: "local-proxy", Label: "本机代理",
				Description: "代理模式，转发到本机 127.0.0.1:19132",
				Values:      map[string]any{"connection_mode": ConnectionProxy, "upstream": "127.0.0.1:19132"},
			},
			{
				Key: "local-transfer", Label: "本机转服",
				Description: "转服模式，中转 127.0.0.1:19133 → 目标 127.0.0.1:19134",
				Values: map[string]any{
					"connection_mode": ConnectionTransfer,
					"limbo_upstream":  "127.0.0.1:19133",
					"upstream":        "127.0.0.1:19134",
				},
			},
			{
				Key: "remote-server", Label: "远端服务器",
				Description: "代理模式，填写远端服务器地址",
				Values:      map[string]any{"connection_mode": ConnectionProxy, "upstream": ""},
			},
		},
	}
}

func profileFieldSchemas() []FieldSchema {
	maxPlayersMin, maxPlayersMax := intRange(2, 10)
	minLevelMin, minLevelMax := intRange(0, 1000)
	protocolMin, protocolMax := intRange(1, 255)
	retryMin, retryMax := intRange(5, 300)
	readyMin, readyMax := intRange(0, 300)
	refreshMin, refreshMax := intRange(0, 1440)
	tagOptions := []FieldOption{
		{Value: "0", Label: "生存"}, {Value: "1", Label: "创造"}, {Value: "2", Label: "冒险"}, {Value: "3", Label: "模拟"},
		{Value: "4", Label: "动作"}, {Value: "5", Label: "建筑"}, {Value: "6", Label: "对抗"}, {Value: "7", Label: "休闲"},
	}
	return []FieldSchema{
		// Connection
		{Key: "name", Label: "方案名称", Group: "connection", Type: "text", Required: true, MaxLength: 64,
			Help: "用于在账号和仪表盘中识别"},
		{Key: "connection_mode", Label: "连接方式", Group: "connection", Type: "select", Default: ConnectionProxy,
			Options: []FieldOption{
				{Value: ConnectionProxy, Label: "代理模式（推荐）"},
				{Value: ConnectionTransfer, Label: "转服模式（先进中转房间）"},
			},
			Help: "每个方案可以独立选择；两种方式都要求服务器支持网易协议，CubeDock 不会把网易协议转换成标准 Bedrock"},
		{Key: "upstream", Label: "服务器地址", Group: "connection", Type: "text", Required: true,
			Help: "格式 IP:端口，例如 127.0.0.1:19132；代理模式是本地服务器，转服模式是最终目标服务器。服务器必须支持网易协议（RakNet v8），标准 Bedrock 服务器不能直接用"},
		{Key: "proxy_protocol_v2", Label: "启用 PROXY Protocol v2", Group: "connection", Type: "switch", Default: false,
			Help: "代理模式下把玩家真实 IP 通过 HAProxy PROXY v2 头传给后端服务器；上游必须支持 PPv2，并把 CubeDock 的出口 IP 加入白名单，否则连接会超时。玩家经 TURN 中继加入时无法确定真实 IP，该连接会明确失败"},
		{Key: "lobby_protocol_id", Label: "房间协议版本", Group: "connection", Type: "number", Default: 43,
			Min: protocolMin, Max: protocolMax, Help: "默认 43。只有确认客户端或服务器版本变化时才需要改"},
		{Key: "lobby_platform", Label: "登录平台字节（实验）", Group: "connection", Type: "select", Default: "0",
			Advanced: true, Numeric: true,
			Options: []FieldOption{
				{Value: "0", Label: "不发送（默认）"},
				{Value: "1", Label: "1 · PC"},
				{Value: "2", Label: "2 · PE（CubeDock）"},
			},
			Help: "可选地在 TanLobby 登录包尾部附加平台字节：0 不发送，1=PC，2=PE；官方客户端会在登录包末尾发送 1（PC）/2（PE）"},
		// Room
		{Key: "room_name", Label: "房间名称", Group: "room", Type: "text", Required: true, MaxLength: 40,
			Default: "来和我一起玩吧！",
			Help:    "创建房间时写入大厅展示的房间名；从下拉栏选择内置名称或直接输入，普通账号只能选择内置名称，方块俱乐部/VIP 账号可自定义（自定义名称可能被网易拒绝）"},
		{Key: "room_password", Label: "房间密码", Group: "room", Type: "password", MaxLength: 64,
			Help: "网易客户端使用 6 位数字密码；留空表示无密码"},
		{Key: "room_game_version", Label: "房间版本", Group: "room", Type: "text", Default: "1.21.130.0", Advanced: true,
			Help: "创建房间时上报的游戏版本号，一般保持 1.21.130.0；只有网易更新客户端、确认版本变化后才需要改"},
		{Key: "game_type", Label: "游戏模式", Group: "room", Type: "select", Default: "0", Numeric: true,
			Options: []FieldOption{
				{Value: "0", Label: "生存"}, {Value: "1", Label: "创造"}, {Value: "2", Label: "冒险"},
			},
			Help: "创建房间时写入的大厅标记；实际游戏规则由后端服务器决定"},
		{Key: "max_players", Label: "房间总人数（含 CubeDock）", Group: "room", Type: "number", Default: 10,
			Min: maxPlayersMin, Max: maxPlayersMax, Help: "网易房间最多 10 人，CubeDock 自己占 1 个名额"},
		{Key: "min_level", Label: "准入等级", Group: "room", Type: "number", Default: 0,
			Min: minLevelMin, Max: minLevelMax, Help: "大厅界面范围 0–50；0 表示不限制"},
		{Key: "privacy", Label: "公开性", Group: "room", Type: "select", Default: "0", Numeric: true,
			Options: []FieldOption{
				{Value: "0", Label: "所有人可见"},
				{Value: "1", Label: "好友可见"},
				{Value: "2", Label: "仅受邀"},
			},
			Help: "仅受邀时房间不会出现在大厅，只能用房间号或邀请进入；邀请时会自动加入白名单"},
		{Key: "disallow_pc", Label: "仅允许手机端进房", Group: "room", Type: "switch", Default: false,
			Help: "关闭后会在大厅写入「仅 PE」平台位；创建后可在房间设置里在线修改"},
		{Key: "player_auth", Label: "默认成员权限", Group: "room", Type: "select", Default: "1", Numeric: true,
			Options: []FieldOption{
				{Value: "0", Label: "访客"},
				{Value: "1", Label: "成员（默认）"},
				{Value: "2", Label: "管理员"},
			},
			Help: "新成员进入房间时获得的默认权限；写入大厅房间字段，实际权限仍由后端服务器决定"},
		{Key: "auto_accept_friends", Label: "自动同意好友申请", Group: "room", Type: "switch", Default: true,
			Help: "自动同意通过游戏内发来的好友申请；「好友可见 / 仅受邀」房间会自动跳过，避免陌生人通过好友申请进入"},
		{Key: "allow_pvp", Label: "允许 PvP（大厅标记）", Group: "room", Type: "switch", Default: true,
			Help: "只影响网易房间的 PvP 标记；实际 PvP 规则由后端服务器/存档决定（在线修改关闭时不会改变该字段）"},
		{Key: "room_tags", Label: "大厅标签", Group: "room", Type: "tags", Max: intPtr(2), Options: tagOptions,
			Help: "最多选择 2 个；用于联机大厅展示，和 PvP、默认权限等后端规则无关"},
		{Key: "item_ids", Label: "房间组件", Group: "room", Type: "item_ids", Max: intPtr(8),
			Help: "创建房间时写入 TanCreateRoomRequest.ItemIDs；最多 8 个，不要求账号已拥有，保存后需重启房间生效"},
		// Packs
		{Key: "limbo_packs_dir", Label: "资源包目录", Group: "packs", Type: "text",
			Help: "留空时使用数据目录下 packs/<方案ID>/，避免不同服务器的资源包混在一起"},
		{Key: "limbo_auto_pull_packs", Label: "自动拉取后端资源包", Group: "packs", Type: "switch", Default: true,
			Help: "开房前用假机器人从后端服务器拉取缺失的资源包并去重"},
		// Limbo form
		{Key: "limbo_upstream", Label: "中转服务器地址", Group: "limbo", Type: "text",
			Help: "转服模式下的中转（Limbo）服务器地址，格式 IP:端口"},
		{Key: "auto_transfer", Label: "自动转服（不显示提示页面）", Group: "limbo", Type: "switch", Default: true,
			Help: "默认开启：资源包完成后自动转服。关闭后玩家需要在提示页面点击按钮才会转服"},
		{Key: "limbo_form_title", Label: "提示页面标题", Group: "limbo", Type: "text", MaxLength: 64,
			Default: "CubeDock Limbo"},
		{Key: "limbo_form_content", Label: "提示页面内容", Group: "limbo", Type: "textarea", MaxLength: 2000,
			Default: "点击下方按钮进入服务器。"},
		{Key: "limbo_form_button", Label: "按钮文字", Group: "limbo", Type: "text", MaxLength: 64, Default: "进入服务器"},
		{Key: "transfer_targets", Label: "转服目标菜单", Group: "limbo", Type: "targets", Max: intPtr(MaxTransferTargets),
			Help: "最多 8 个。关闭「自动转服」后提示页面为每个目标显示一个按钮并转服到对应地址；留空时使用上面的「服务器地址」；开启「自动转服」时直接转服到「服务器地址」，菜单被忽略"},
		// Advanced
		{Key: "ready_broadcast_seconds", Label: "就绪广播间隔（秒）", Group: "connection", Type: "number",
			Default: 0, Min: readyMin, Max: readyMax, Advanced: true,
			Help: "0 跟随全局设置（默认 2 秒）；1–300 秒按方案覆盖 SAY_READY 广播间隔"},
		{Key: "retry_seconds", Label: "掉线重试间隔（秒）", Group: "connection", Type: "number", Default: 10,
			Min: retryMin, Max: retryMax, Advanced: true,
			Help: "房间掉线后等待多久重连，默认 10 秒（5–300 秒）；连续失败会指数退避到最多 90 秒"},
		{Key: "room_refresh_minutes", Label: "定时刷新房间（分钟）", Group: "connection", Type: "number",
			Default: 0, Min: refreshMin, Max: refreshMax, Advanced: true,
			Help: "0 关闭（默认）；1–1440 分钟。到期会断开所有玩家并生成新的房间号"},
	}
}
