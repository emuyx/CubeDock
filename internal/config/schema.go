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
	retryMin, retryMax := intRange(1, 600)
	readyMin, readyMax := intRange(0, 300)
	refreshMin, refreshMax := intRange(0, 1440)
	tagOptions := []FieldOption{
		{Value: "0", Label: "生存"}, {Value: "1", Label: "创造"}, {Value: "2", Label: "冒险"}, {Value: "3", Label: "模拟"},
		{Value: "4", Label: "动作"}, {Value: "5", Label: "建筑"}, {Value: "6", Label: "竞技"}, {Value: "7", Label: "休闲"},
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
			Help: "两种方式都要求服务器支持网易协议；每个方案可以独立选择"},
		{Key: "upstream", Label: "服务器地址", Group: "connection", Type: "text", Required: true,
			Help: "格式 IP:端口；代理模式是本地服务器，转服模式是最终目标服务器"},
		{Key: "proxy_protocol_v2", Label: "启用 PROXY Protocol v2", Group: "connection", Type: "switch", Default: false,
			Help: "代理模式下把玩家真实 IP 通过 HAProxy PROXY v2 头传给后端服务器；后端需支持 PROXY v2"},
		{Key: "lobby_protocol_id", Label: "大厅协议版本", Group: "connection", Type: "number", Default: 43,
			Min: protocolMin, Max: protocolMax, Help: "默认 43。只有确认客户端或服务器版本变化时才需要改"},
		{Key: "lobby_platform", Label: "登录平台字节", Group: "connection", Type: "select", Default: "0", Advanced: true,
			Options: []FieldOption{
				{Value: "0", Label: "不发送（旧版已验证形状）"},
				{Value: "1", Label: "PC（x19）"},
				{Value: "2", Label: "PE（手游）"},
			},
			Help: "可选地在 TanLobby 登录包尾部附加平台字节：0 不发送，1=PC，2=PE"},
		// Room
		{Key: "room_name", Label: "房间名", Group: "room", Type: "text", Required: true, MaxLength: 40,
			Default: "来和我一起玩吧！", Help: "创建房间时写入大厅展示的房间名"},
		{Key: "room_password", Label: "房间密码", Group: "room", Type: "password", MaxLength: 64,
			Help: "留空表示无密码"},
		{Key: "room_game_version", Label: "房间版本", Group: "room", Type: "text", Default: "1.21.130.0",
			Help: "创建房间时上报的游戏版本号"},
		{Key: "game_type", Label: "游戏模式", Group: "room", Type: "select", Default: "0",
			Options: []FieldOption{
				{Value: "0", Label: "生存"}, {Value: "1", Label: "创造"}, {Value: "2", Label: "冒险"},
			},
			Help: "创建房间时写入；实际游戏规则由后端服务器决定"},
		{Key: "max_players", Label: "房间总人数（含 CubeDock）", Group: "room", Type: "number", Default: 10,
			Min: maxPlayersMin, Max: maxPlayersMax, Help: "网易房间最多 10 人，CubeDock 自己占 1 个名额"},
		{Key: "min_level", Label: "准入等级", Group: "room", Type: "number", Default: 0,
			Min: minLevelMin, Max: minLevelMax, Help: "大厅界面范围 0–50；0 表示不限制"},
		{Key: "privacy", Label: "可见范围", Group: "room", Type: "select", Default: "0",
			Options: []FieldOption{
				{Value: "0", Label: "所有人可见"},
				{Value: "1", Label: "好友可见"},
				{Value: "2", Label: "仅受邀"},
			},
			Help: "仅受邀时房间不会出现在大厅，只能用房间号或邀请进入"},
		{Key: "disallow_pc", Label: "仅允许手机端进房", Group: "room", Type: "switch", Default: false,
			Help: "设置 ONLY_PE 平台位，禁止 PC 版加入"},
		{Key: "player_auth", Label: "默认成员权限", Group: "room", Type: "select", Default: "1",
			Options: []FieldOption{
				{Value: "0", Label: "访客"},
				{Value: "1", Label: "成员（默认）"},
				{Value: "2", Label: "管理员"},
			},
			Help: "新成员进入房间时获得的默认权限"},
		{Key: "auto_accept_friends", Label: "自动同意好友申请", Group: "room", Type: "switch", Default: true,
			Help: "自动同意通过游戏内发来的好友申请"},
		{Key: "allow_pvp", Label: "PvP 标记", Group: "room", Type: "switch", Default: true,
			Help: "写入大厅卡片的 PvP 标记（在线修改关闭时不会改变该字段）"},
		{Key: "room_tags", Label: "大厅标签", Group: "room", Type: "tags", Max: intPtr(2), Options: tagOptions,
			Help: "最多选择 2 个标签"},
		{Key: "item_ids", Label: "展示组件", Group: "room", Type: "item_ids", Max: intPtr(8),
			Help: "创建房间时写入 TanCreateRoomRequest.ItemIDs；最多 8 个，不要求账号已拥有"},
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
		// Advanced
		{Key: "ready_broadcast_seconds", Label: "就绪广播间隔（秒）", Group: "connection", Type: "number",
			Default: 0, Min: readyMin, Max: readyMax, Advanced: true,
			Help: "0 跟随全局设置；覆盖本方案的 SAY_READY 广播间隔（1–300 秒）"},
		{Key: "retry_seconds", Label: "重试间隔（秒）", Group: "connection", Type: "number", Default: 10,
			Min: retryMin, Max: retryMax, Advanced: true,
			Help: "失败后的基础重试间隔，连续失败会指数退避到最多 90 秒"},
		{Key: "room_refresh_minutes", Label: "定时刷新房间（分钟）", Group: "connection", Type: "number",
			Default: 0, Min: refreshMin, Max: refreshMax, Advanced: true,
			Help: "0 关闭；每隔这么多分钟重建房间并请求新房间号"},
	}
}
