// In-memory API used by the local demo build. It mirrors the shapes of the
// real handlers so the demo reuses the same self-built console UI.

const nowISO = () => new Date().toISOString();
const clock = () => new Date().toTimeString().slice(0, 8);
const future = new Date(Date.now() + 6 * 3600 * 1000).toISOString();

const profileDefaults = {
  lobby_protocol_id: 43,
  lobby_platform: 0,
  room_game_version: '1.21.130.0',
  room_password: '',
  room_tags: [],
  item_ids: [],
  min_level: 0,
  max_players: 10,
  privacy: 0,
  friends_only: false,
  disallow_pc: false,
  auto_accept_friends: true,
  allow_pvp: true,
  proxy_protocol_v2: false,
  player_auth: 1,
  game_type: 0,
  ready_broadcast_seconds: 0,
  room_refresh_minutes: 0,
  retry_seconds: 10,
  limbo_auto_pull_packs: true,
  auto_transfer: true,
  limbo_form_title: 'CubeDock Limbo',
  limbo_form_content: '点击下方按钮进入服务器。',
  limbo_form_button: '进入服务器',
  transfer_targets: [],
};

const profiles = [
  {
    ...profileDefaults,
    id: 'default',
    name: '默认配置',
    connection_mode: 'proxy',
    upstream: '127.0.0.1:19132',
    limbo_upstream: '127.0.0.1:19133',
    limbo_packs_dir: '',
    room_name: '周末联机',
    item_ids: ['4632802189343756763'],
  },
  {
    ...profileDefaults,
    id: 'creative',
    name: '创造服',
    connection_mode: 'transfer',
    upstream: '127.0.0.1:19134',
    limbo_upstream: '127.0.0.1:19135',
    limbo_packs_dir: '演示/packs/creative',
    room_name: '创造服中转',
    auto_accept_friends: false,
    transfer_targets: [
      { name: '生存服', address: '127.0.0.1:19136', note: '主推' },
      { name: '创造服', address: '127.0.0.1:19137', note: '' },
    ],
  },
];

// Component-center fixtures shared by the owned list and search. Ids stay
// strings so 19-digit values survive the demo build's JSON.
const demoComponents = [
  {
    item_id: '4632802189343756763',
    name: '经典材质',
    size: '1491569',
    points: 0,
    diamond: 0,
    first_type: 3,
    second_type: 11,
    normal_number: '1000001',
    vanity_number: '',
    developer: '开发组搬运工',
  },
  {
    item_id: '4652730413455927007',
    name: '新手专属材质包',
    size: '145795',
    points: 0,
    diamond: 0,
    first_type: 3,
    second_type: 11,
    normal_number: '1000002',
    vanity_number: '',
    developer: '网易官方',
  },
  {
    item_id: '4652731824186110452',
    name: '新手教程玩法展示',
    size: '137498',
    points: 0,
    diamond: 0,
    first_type: 2,
    second_type: 6,
    normal_number: '1000003',
    vanity_number: '',
    developer: '网易官方',
  },
  {
    item_id: '4692104640081306708',
    name: '三叉戟趋同原版',
    size: '27713',
    points: 0,
    diamond: 0,
    first_type: 3,
    second_type: 11,
    normal_number: '0682359',
    vanity_number: '',
    developer: '吟空学长',
  },
  {
    item_id: '4692052136742230633',
    name: '极简卡通',
    size: '2667224',
    points: 0,
    diamond: 0,
    first_type: 3,
    second_type: 11,
    normal_number: '1000005',
    vanity_number: 'CUTE001',
    developer: '像素奇',
  },
  {
    item_id: '4692052136742230001',
    name: '星辉材质',
    size: '880128',
    points: 500,
    diamond: 0,
    first_type: 3,
    second_type: 11,
    normal_number: '1000007',
    vanity_number: '',
    developer: '像素奇',
  },
  {
    item_id: '4637470219332385336',
    name: 'S3D立体材质 重制版',
    size: '22704178',
    points: 0,
    diamond: 1000,
    first_type: 3,
    second_type: 11,
    normal_number: '1000006',
    vanity_number: '',
    developer: '立体工坊',
  },
];

// Owned/developer list endpoints omit codes, developer names and images, like
// the real APIs; the UI fills them from the detail endpoint.
const minimalComponent = component => ({
  item_id: component.item_id,
  name: component.name,
  size: component.size,
  diamond: component.diamond,
  first_type: component.first_type,
  second_type: component.second_type,
});

const state = {
  autoFriend: new Set(),
  // Owned lists are per account, so switching the browse account changes them.
  ownedItems: [
    new Set(['4632802189343756763', '4652730413455927007', '4652731824186110452']),
    new Set(['4692104640081306708']),
    new Set(['4652731824186110452', '4692052136742230633']),
  ],
  config: {
    profiles,
    limbo_path: '',
    auto_start: false,
    web_port: 18321,
    lan_access: false,
    debug: false,
    keep_alive: true,
    keep_alive_minutes: 30,
    player_history: true,
    ready_broadcast_seconds: 2,
  },
  accounts: [
    {
      email: 'demo@example.com',
      label: '主号',
      name: '方块小助手',
      uid: '10001',
      level: 12,
      platform: 'interop',
      expires_at: future,
      profile_id: 'default',
    },
    {
      email: 'alt@example.com',
      label: '副号',
      name: '矿工阿明',
      uid: '10002',
      level: 8,
      platform: 'interop',
      expires_at: future,
      profile_id: 'default',
    },
    {
      email: 'creative@example.com',
      label: '创造号',
      name: '建筑大师',
      uid: '10003',
      level: 21,
      platform: 'interop',
      expires_at: future,
      profile_id: 'creative',
    },
  ],
  running: new Set(),
  startedAt: {},
  players: [],
  playerDirectory: [
    {
      uid: '1001',
      name: '玩家1-A',
      former_names: ['老玩家A'],
      addresses: ['203.0.113.20'],
      device_os: 'Android',
      device_model: 'Pixel 8',
      client_version: '1.21.130',
      device_hash: 'a1b2c3d4e5f6',
      first_seen: '2027-01-01T10:00:00+08:00',
      last_seen: '2027-01-02T11:00:00+08:00',
      seen_count: 2,
    },
    {
      uid: '1003',
      name: '玩家2-A',
      addresses: ['198.51.100.30'],
      device_os: 'Windows',
      device_model: 'PC',
      client_version: '1.21.130',
      device_hash: '0f1e2d3c4b5a',
      first_seen: '2027-01-02T09:00:00+08:00',
      last_seen: '2027-01-02T12:00:00+08:00',
      seen_count: 1,
    },
  ],
  waitingMembers: [],
  savedPasswords: {},
  playerSeq: 0,
  friendRequests: [
    { uid: '9007199254740993', name: '想一起玩的小林', apply_time: '1710000000' },
    { uid: '9002', name: '建筑爱好者', apply_time: '1710000500' },
  ],
  socialGroups: [
    { id: 1, name: '好友' },
    { id: 2, name: '同学' },
  ],
  socialFriends: [
    { uid: '10011', pe_uid: '10011', name: '红石阿岚', mark: '', group_id: 1, avatar_url: '', online: true },
    { uid: '10012', pe_uid: '10012', name: '矿工阿明', mark: '夜班', group_id: 1, avatar_url: '', online: false },
    { uid: '10013', pe_uid: '10013', name: '建筑大师', mark: '', group_id: 2, avatar_url: '', online: true },
    { uid: '10014', pe_uid: '10014', name: '想一起玩的小林', mark: '', group_id: 0, avatar_url: '', online: false },
  ],
  events: [
    { seq: 1, time: '09:12:01', source: '系统', level: 'info', message: '演示数据已载入；所有操作只在当前页面生效。' },
    {
      seq: 2,
      time: '09:12:03',
      source: '系统',
      level: 'info',
      message: '两个账号使用「默认配置」（代理），一个账号使用「创造服」（转服）。',
    },
  ],
  eventSeq: 2,
  packs: {
    default: {
      dir: '演示/packs/default',
      packs: [
        {
          file: 'demo-ui_1.0.0.mcpack',
          name: '演示界面包',
          uuid: '11111111-2222-3333-4444-555555555555',
          version: '1.0.0',
          size: 1048576,
        },
      ],
    },
    creative: {
      dir: '演示/packs/creative',
      packs: [
        {
          file: 'demo-audio_1.0.0.mcpack',
          name: '演示音效包',
          uuid: '66666666-7777-8888-9999-000000000000',
          version: '1.0.0',
          size: 524288,
        },
      ],
    },
  },
};

const append = (source, message, level = 'info', room = 0, profile = '') => {
  state.eventSeq += 1;
  state.events = [
    ...state.events.slice(-299),
    { seq: state.eventSeq, time: clock(), source, level, message, room, profile },
  ];
};

const profileOf = account =>
  state.config.profiles.find(profile => profile.id === (account.profile_id || 'default')) || state.config.profiles[0];

const accountView = () =>
  state.accounts.map((account, index) => {
    const profile = profileOf(account);
    return {
      index,
      ...account,
      profile_id: profile?.id || '',
      profile_name: profile?.name || '',
      connection_mode: profile?.connection_mode || 'proxy',
    };
  });

const playerView = () =>
  state.players.map(player => ({
    ...player,
    uptime_seconds:
      Math.max(0, Math.round((Date.now() - new Date(player.joined_at).getTime()) / 1000)) || player.uptime_seconds,
  }));

function makePlayer(name, roomIndex, packets) {
  state.playerSeq += 1;
  return {
    id: `p${state.playerSeq}`,
    name,
    room: roomIndex + 1,
    room_id: 600000 + roomIndex,
    room_player_id: 1000 + state.playerSeq,
    account: state.accounts[roomIndex]?.name || '演示账号',
    state: 'joined',
    started_at: nowISO(),
    joined_at: nowISO(),
    uptime_seconds: 42,
    up_packets: packets,
    down_packets: packets * 3,
    device_os: roomIndex % 2 === 0 ? 'Android' : 'Windows',
    device_model: roomIndex % 2 === 0 ? 'Pixel 8' : 'PC',
    client_version: '1.21.130',
    device_hash: 'demo12345678',
    endpoint_kind: roomIndex % 2 === 0 ? 'srflx' : 'relay',
    idle_seconds: 3,
  };
}

function roomsView() {
  return state.accounts.map((account, index) => {
    const profile = profileOf(account);
    const running = state.running.has(index);
    const players = state.players.filter(player => player.room === index + 1).length;
    const waiting = state.waitingMembers.filter(member => member.room === index + 1).length;
    return {
      phase: running ? 'online' : 'stopped',
      room_id: running ? 600000 + index : 0,
      players,
      room_members: running ? players + waiting : 0,
      account: account.name || account.label || account.email,
      profile_id: profile?.id || '',
      profile_name: profile?.name || '',
      connection_mode: profile?.connection_mode || 'proxy',
      protocol_id: running ? profile?.lobby_protocol_id || 43 : 0,
      upstream_online: running,
      upstream_version: running ? profile?.room_game_version || '' : '',
      connected_at: running ? state.startedAt[index] || nowISO() : '',
      retry_at: '',
      attempts: 0,
      last_error: '',
      auto_friend_members: state.autoFriend?.has(index) || false,
    };
  });
}

function startAccount(index) {
  if (index < 0 || index >= state.accounts.length) throw new Error('账号序号无效');
  if (state.running.has(index)) return;
  state.running.add(index);
  state.startedAt[index] = nowISO();
  const account = state.accounts[index];
  const profile = profileOf(account);
  append('系统', `房间 ${index + 1} 正在启动（${profile?.name || '默认配置'}）`, 'info', index + 1, profile?.name);
  if (profile?.connection_mode === 'proxy') {
    state.players = [
      ...state.players,
      makePlayer(`玩家${index + 1}-A`, index, 128),
      makePlayer(`玩家${index + 1}-B`, index, 96),
    ];
  }
  // A NetEase room member that has not entered the upstream world yet.
  state.waitingMembers = [
    ...state.waitingMembers,
    {
      player_id: 9000 + index,
      name: `等待中的玩家${index + 1}`,
      room: index + 1,
      uid: String(900000 + index + 1),
      connected: false,
      in_world: false,
      joined_at: nowISO(),
    },
  ];
  append(`房间 ${index + 1}`, '房间已上线，玩家可以加入了。', 'info', index + 1, profile?.name);
}

function roomMembersView(index) {
  const world = state.players
    .filter(player => player.room === index + 1)
    .map(player => ({
      id: `r${player.room_player_id}`,
      room: index + 1,
      room_player_id: player.room_player_id,
      name: player.name,
      connected: true,
      in_world: true,
      joined_at: player.joined_at,
    }));
  const waiting = state.waitingMembers
    .filter(member => member.room === index + 1)
    .map(member => ({
      ...member,
      id: `r${member.player_id}`,
      room_player_id: member.player_id,
    }));
  return [...world, ...waiting].sort((left, right) => left.room_player_id - right.room_player_id);
}

function stopAccount(index) {
  if (!state.running.has(index)) return;
  state.running.delete(index);
  state.autoFriend?.delete(index);
  const profile = profileOf(state.accounts[index]);
  state.players = state.players.filter(player => player.room !== index + 1);
  state.waitingMembers = state.waitingMembers.filter(member => member.room !== index + 1);
  append(`房间 ${index + 1}`, '房间已停止。', 'info', index + 1, profile?.name);
}

function startAll() {
  state.accounts.forEach((_, index) => startAccount(index));
}

function stopAll() {
  [...state.running].forEach(index => stopAccount(index));
}

function status() {
  const rooms = roomsView();
  const accounts = accountView();
  const first = rooms.find(room => room.phase !== 'stopped');
  const running = rooms.some(room => room.phase !== 'stopped');
  return {
    phase: running ? first?.phase || 'online' : 'stopped',
    running,
    room_id: first?.room_id || 0,
    players: state.players.length,
    account: first?.account || accounts[0]?.name || '',
    protocol_id: first?.protocol_id || 0,
    connected_at: first?.connected_at || '',
    retry_at: '',
    attempts: 0,
    last_error: '',
    upstream_online: running,
    upstream_version: first?.upstream_version || '1.21.130.0',
    token_set: accounts.length > 0,
    token_count: accounts.length,
    rooms,
    accounts,
    config: JSON.parse(JSON.stringify(state.config)),
    events: [...state.events],
  };
}

const diagnostics = profileId => {
  const selected = profileId
    ? state.config.profiles.filter(profile => profile.id === profileId)
    : state.config.profiles;
  const checks = [
    {
      id: 'config',
      category: '配置',
      label: '配置有效',
      status: 'ok',
      detail: `${selected.length} 个配置方案：${selected.map(profile => profile.name).join('、')}`,
    },
    { id: 'data_dir', category: '环境', label: '数据目录可读写', status: 'ok', detail: '演示模式：不会写入磁盘' },
    ...selected.map(profile => ({
      id: `upstream-${profile.id}`,
      category: '网络',
      label: `服务器可达 · ${profile.name}`,
      status: 'ok',
      detail: `${profile.upstream} · 演示数据`,
    })),
    {
      id: 'limbo',
      category: '资源',
      label: '中转程序',
      status: selected.some(profile => profile.connection_mode === 'transfer') ? 'ok' : 'skip',
      detail: '演示模式：不启动真实进程',
    },
    {
      id: 'packs',
      category: '资源',
      label: '资源包目录',
      status: selected.some(profile => profile.connection_mode === 'transfer') ? 'ok' : 'skip',
      detail: '演示资源包（不会落盘）',
    },
    { id: 'accounts', category: '账号', label: '网易账号', status: 'ok', detail: `${state.accounts.length} 个账号` },
    { id: 'mode', category: '配置', label: '房间策略', status: 'ok', detail: '未发现冲突' },
    {
      id: 'locks',
      category: '账号',
      label: '账号占用',
      status: state.running.size ? 'skip' : 'ok',
      detail: state.running.size ? '有房间运行中，跳过账号占用检查' : '账号占用检查通过',
    },
    { id: 'webui', category: '控制台', label: 'WebUI 资源', status: 'ok', detail: '控制台页面可用' },
    { id: 'admin', category: '控制台', label: '管理员密码', status: 'ok', detail: '演示模式' },
    { id: 'logs', category: '控制台', label: '日志目录', status: 'ok', detail: '演示日志（不会落盘）' },
  ];
  const summary = checks.reduce((out, check) => ({ ...out, [check.status]: (out[check.status] || 0) + 1 }), {});
  return {
    generated_at: nowISO(),
    runtime: {
      version: 'demo',
      commit: 'demo',
      go: '演示环境',
      os: 'browser',
      arch: 'wasm',
      data_dir: '演示模式（不会写入磁盘）',
      web_port: state.config.web_port,
    },
    summary,
    checks,
  };
};

function backup(includePassword, includePii = false) {
  const config = JSON.parse(JSON.stringify(state.config));
  if (!includePassword) {
    config.profiles.forEach(profile => {
      profile.room_password = '';
    });
  }
  const accounts = includePii
    ? accountView()
    : accountView().map(account => ({
        ...account,
        email: '***@***',
        label: '',
        uid: account.uid ? `***${String(account.uid).slice(-2)}` : '',
        avatar_url: '',
      }));
  return {
    format: 2,
    app: 'CubeDock',
    version: 'demo',
    exported_at: nowISO(),
    config,
    accounts,
    note: includePii
      ? '演示备份：包含配置方案和完整账号信息（邮箱/UID），不包含网易登录凭证或方案分配。'
      : '演示备份：包含配置方案和账号信息（默认隐去邮箱/UID/头像/备注），不包含网易登录凭证或方案分配。',
  };
}

function consoleCommand(command) {
  const text = String(command || '').trim();
  if (!text) throw new Error('请输入命令');
  const [name, ...rest] = text.split(/\s+/);
  const arg = rest.join(' ');
  if (name === 'help') {
    return [
      '可用命令：',
      'list — 查看玩家',
      'kick <ID|名称> — 断开玩家',
      'transfer <ID|名称> <host:port> — 转服（实验）',
    ];
  }
  if (name === 'list') {
    if (!state.players.length) return ['当前没有在线玩家。'];
    return state.players.map(
      player =>
        `${player.id}  ${player.name}  房间 ${player.room}  在线  ↑ ${player.up_packets} / ↓ ${player.down_packets}`,
    );
  }
  if (name === 'kick') {
    const player = state.players.find(item => item.id === arg || item.name === arg);
    if (!arg || !player) throw new Error('未找到玩家');
    state.players = state.players.filter(item => item.id !== player.id);
    append('控制台', `管理员已断开玩家 ${player.name || player.id}`, 'info', player.room);
    return [`已断开 ${player.name || player.id}`];
  }
  if (name === 'transfer') {
    const [target, address] = arg.split(/\s+/);
    const player = state.players.find(item => item.id === target || item.name === target);
    if (!player || !address) throw new Error('用法：transfer <ID|名称> <host:port>');
    append('控制台', `已请求玩家 ${player.name} 转服到 ${address}`, 'info', player.room);
    return [`已请求 ${player.name} 转服到 ${address}`];
  }
  throw new Error('未知命令；输入 help 查看可用命令');
}

const delay = ms => new Promise(resolve => window.setTimeout(resolve, ms));

const json = (data, statusCode = 200) =>
  new Response(JSON.stringify(data), {
    status: statusCode,
    headers: { 'Content-Type': 'application/json; charset=utf-8' },
  });

const failure = message =>
  new Response(message, { status: 400, headers: { 'Content-Type': 'text/plain; charset=utf-8' } });

function addDemoAccount({ email = '', name = '', label = '', profile_id = 'default' } = {}) {
  const count = state.accounts.length + 1;
  const account = {
    email: email || `demo${count}@example.com`,
    label: label || '演示账号',
    name: name || `演示账号 ${count}`,
    uid: String(10000 + count),
    level: 5 + count,
    platform: 'interop',
    expires_at: future,
    profile_id,
  };
  state.accounts.push(account);
  if (!state.ownedItems) state.ownedItems = [];
  state.ownedItems.push(new Set());
  const profile = profileOf(account);
  append('账号', `已添加演示账号 ${account.name}（${profile?.name || '默认配置'}）`);
  return account;
}

function upsertDemoAccount(index, fields = {}) {
  const target = Number(index);
  if (Number.isInteger(target) && state.accounts[target]) {
    const current = state.accounts[target];
    state.accounts[target] = {
      ...current,
      email: fields.email || current.email,
      label: fields.label || current.label,
      name: fields.name || current.name,
      profile_id: fields.profile_id || current.profile_id,
      expires_at: future,
    };
    append('账号', `已更新房间 ${target + 1} 的登录：${state.accounts[target].name}`);
    return { account: state.accounts[target], index: target, updated: true };
  }
  return { account: addDemoAccount(fields), index: state.accounts.length - 1, updated: false };
}

// Mirrors config.ProfileSchema in internal/config/schema.go; keep the groups,
// labels, help text, bounds, defaults and templates in sync with the server
// schema (the demo has no Go backend to serve it).
const demoProfileSchema = {
  version: 1,
  groups: [
    { key: 'connection', label: '连接' },
    { key: 'room', label: '房间' },
    { key: 'packs', label: '资源包' },
    { key: 'limbo', label: '提示页面' },
  ],
  fields: [
    // Connection
    {
      key: 'name',
      label: '方案名称',
      group: 'connection',
      type: 'text',
      required: true,
      max_length: 64,
      help: '用于在账号和仪表盘中识别',
    },
    {
      key: 'connection_mode',
      label: '连接方式',
      group: 'connection',
      type: 'select',
      default: 'proxy',
      options: [
        { value: 'proxy', label: '代理模式（推荐）' },
        { value: 'transfer', label: '转服模式（先进中转房间）' },
      ],
      help: '每个方案可以独立选择；两种方式都要求服务器支持网易协议，CubeDock 不会把网易协议转换成标准 Bedrock',
    },
    {
      key: 'upstream',
      label: '服务器地址',
      group: 'connection',
      type: 'text',
      required: true,
      help: '格式 IP:端口，例如 127.0.0.1:19132；代理模式是本地服务器，转服模式是最终目标服务器。服务器必须支持网易协议（RakNet v8），标准 Bedrock 服务器不能直接用',
    },
    {
      key: 'proxy_protocol_v2',
      label: '启用 PROXY Protocol v2',
      group: 'connection',
      type: 'switch',
      default: false,
      help: '代理模式下把玩家真实 IP 通过 HAProxy PROXY v2 头传给后端服务器；上游必须支持 PPv2，并把 CubeDock 的出口 IP 加入白名单，否则连接会超时。玩家经 TURN 中继加入时无法确定真实 IP，该连接会明确失败',
    },
    {
      key: 'lobby_protocol_id',
      label: '房间协议版本',
      group: 'connection',
      type: 'number',
      default: 43,
      min: 1,
      max: 255,
      help: '默认 43。只有确认客户端或服务器版本变化时才需要改',
    },
    {
      key: 'lobby_platform',
      label: '登录平台字节（实验）',
      group: 'connection',
      type: 'select',
      default: '0',
      advanced: true,
      numeric: true,
      options: [
        { value: '0', label: '不发送（默认）' },
        { value: '1', label: '1 · PC' },
        { value: '2', label: '2 · PE（CubeDock）' },
      ],
      help: '可选地在 TanLobby 登录包尾部附加平台字节：0 不发送，1=PC，2=PE；官方客户端会在登录包末尾发送 1（PC）/2（PE）',
    },
    // Room
    {
      key: 'room_name',
      label: '房间名称',
      group: 'room',
      type: 'text',
      required: true,
      max_length: 40,
      default: '来和我一起玩吧！',
      help: '创建房间时写入大厅展示的房间名；从下拉栏选择内置名称或直接输入，普通账号只能选择内置名称，方块俱乐部/VIP 账号可自定义（自定义名称可能被网易拒绝）',
    },
    {
      key: 'room_password',
      label: '房间密码',
      group: 'room',
      type: 'password',
      max_length: 64,
      help: '网易客户端使用 6 位数字密码；留空表示无密码',
    },
    {
      key: 'room_game_version',
      label: '房间版本',
      group: 'room',
      type: 'text',
      default: '1.21.130.0',
      advanced: true,
      help: '创建房间时上报的游戏版本号，一般保持 1.21.130.0；只有网易更新客户端、确认版本变化后才需要改',
    },
    {
      key: 'game_type',
      label: '游戏模式',
      group: 'room',
      type: 'select',
      default: '0',
      numeric: true,
      options: [
        { value: '0', label: '生存' },
        { value: '1', label: '创造' },
        { value: '2', label: '冒险' },
      ],
      help: '创建房间时写入的大厅标记；实际游戏规则由后端服务器决定',
    },
    {
      key: 'max_players',
      label: '房间总人数（含 CubeDock）',
      group: 'room',
      type: 'number',
      default: 10,
      min: 2,
      max: 10,
      help: '网易房间最多 10 人，CubeDock 自己占 1 个名额',
    },
    {
      key: 'min_level',
      label: '准入等级',
      group: 'room',
      type: 'number',
      default: 0,
      min: 0,
      max: 1000,
      help: '大厅界面范围 0–50；0 表示不限制',
    },
    {
      key: 'privacy',
      label: '公开性',
      group: 'room',
      type: 'select',
      default: '0',
      numeric: true,
      options: [
        { value: '0', label: '所有人可见' },
        { value: '1', label: '好友可见' },
        { value: '2', label: '仅受邀' },
      ],
      help: '仅受邀时房间不会出现在大厅，只能用房间号或邀请进入；邀请时会自动加入白名单',
    },
    {
      key: 'disallow_pc',
      label: '仅允许手机端进房',
      group: 'room',
      type: 'switch',
      default: false,
      help: '关闭后会在大厅写入「仅 PE」平台位；创建后可在房间设置里在线修改',
    },
    {
      key: 'player_auth',
      label: '默认成员权限',
      group: 'room',
      type: 'select',
      default: '1',
      numeric: true,
      options: [
        { value: '0', label: '访客' },
        { value: '1', label: '成员（默认）' },
        { value: '2', label: '管理员' },
      ],
      help: '新成员进入房间时获得的默认权限；写入大厅房间字段，实际权限仍由后端服务器决定',
    },
    {
      key: 'auto_accept_friends',
      label: '自动同意好友申请',
      group: 'room',
      type: 'switch',
      default: true,
      help: '自动同意通过游戏内发来的好友申请；「好友可见 / 仅受邀」房间会自动跳过，避免陌生人通过好友申请进入',
    },
    {
      key: 'allow_pvp',
      label: '允许 PvP（大厅标记）',
      group: 'room',
      type: 'switch',
      default: true,
      help: '只影响网易房间的 PvP 标记；实际 PvP 规则由后端服务器/存档决定（在线修改关闭时不会改变该字段）',
    },
    {
      key: 'room_tags',
      label: '大厅标签',
      group: 'room',
      type: 'tags',
      max: 2,
      options: [
        { value: '0', label: '生存' },
        { value: '1', label: '创造' },
        { value: '2', label: '冒险' },
        { value: '3', label: '模拟' },
        { value: '4', label: '动作' },
        { value: '5', label: '建筑' },
        { value: '6', label: '对抗' },
        { value: '7', label: '休闲' },
      ],
      help: '最多选择 2 个；用于联机大厅展示，和 PvP、默认权限等后端规则无关',
    },
    {
      key: 'item_ids',
      label: '房间组件',
      group: 'room',
      type: 'item_ids',
      max: 8,
      help: '创建房间时写入 TanCreateRoomRequest.ItemIDs；最多 8 个，不要求账号已拥有，保存后需重启房间生效',
    },
    // Packs
    {
      key: 'limbo_packs_dir',
      label: '资源包目录',
      group: 'packs',
      type: 'text',
      help: '留空时使用数据目录下 packs/<方案ID>/，避免不同服务器的资源包混在一起',
    },
    {
      key: 'limbo_auto_pull_packs',
      label: '自动拉取后端资源包',
      group: 'packs',
      type: 'switch',
      default: true,
      help: '开房前用假机器人从后端服务器拉取缺失的资源包并去重',
    },
    // Limbo form
    {
      key: 'limbo_upstream',
      label: '中转服务器地址',
      group: 'limbo',
      type: 'text',
      help: '转服模式下的中转（Limbo）服务器地址，格式 IP:端口',
    },
    {
      key: 'auto_transfer',
      label: '自动转服（不显示提示页面）',
      group: 'limbo',
      type: 'switch',
      default: true,
      help: '默认开启：资源包完成后自动转服。关闭后玩家需要在提示页面点击按钮才会转服',
    },
    {
      key: 'limbo_form_title',
      label: '提示页面标题',
      group: 'limbo',
      type: 'text',
      max_length: 64,
      default: 'CubeDock Limbo',
    },
    {
      key: 'limbo_form_content',
      label: '提示页面内容',
      group: 'limbo',
      type: 'textarea',
      max_length: 2000,
      default: '点击下方按钮进入服务器。',
    },
    {
      key: 'limbo_form_button',
      label: '按钮文字',
      group: 'limbo',
      type: 'text',
      max_length: 64,
      default: '进入服务器',
    },
    {
      key: 'transfer_targets',
      label: '转服目标菜单',
      group: 'limbo',
      type: 'targets',
      max: 8,
      help: '最多 8 个。关闭「自动转服」后提示页面为每个目标显示一个按钮并转服到对应地址；留空时使用上面的「服务器地址」；开启「自动转服」时直接转服到「服务器地址」，菜单被忽略',
    },
    // Advanced connection
    {
      key: 'ready_broadcast_seconds',
      label: '就绪广播间隔（秒）',
      group: 'connection',
      type: 'number',
      default: 0,
      min: 0,
      max: 300,
      advanced: true,
      help: '0 跟随全局设置（默认 2 秒）；1–300 秒按方案覆盖 SAY_READY 广播间隔',
    },
    {
      key: 'retry_seconds',
      label: '掉线重试间隔（秒）',
      group: 'connection',
      type: 'number',
      default: 10,
      min: 5,
      max: 300,
      advanced: true,
      help: '房间掉线后等待多久重连，默认 10 秒（5–300 秒）；连续失败会指数退避到最多 90 秒',
    },
    {
      key: 'room_refresh_minutes',
      label: '定时刷新房间（分钟）',
      group: 'connection',
      type: 'number',
      default: 0,
      min: 0,
      max: 1440,
      advanced: true,
      help: '0 关闭（默认）；1–1440 分钟。到期会断开所有玩家并生成新的房间号',
    },
  ],
  templates: [
    {
      key: 'local-proxy',
      label: '本机代理',
      description: '代理模式，转发到本机 127.0.0.1:19132',
      values: { connection_mode: 'proxy', upstream: '127.0.0.1:19132' },
    },
    {
      key: 'local-transfer',
      label: '本机转服',
      description: '转服模式，中转 127.0.0.1:19133 → 目标 127.0.0.1:19134',
      values: {
        connection_mode: 'transfer',
        limbo_upstream: '127.0.0.1:19133',
        upstream: '127.0.0.1:19134',
      },
    },
    {
      key: 'remote-server',
      label: '远端服务器',
      description: '代理模式，填写远端服务器地址',
      values: { connection_mode: 'proxy', upstream: '' },
    },
  ],
};

export function installDemoApi() {
  if (window.__CUBEDOCK_DEMO_API__) return;
  window.__CUBEDOCK_DEMO_API__ = true;
  const originalFetch = window.fetch.bind(window);

  window.fetch = async (input, init = {}) => {
    const url = typeof input === 'string' ? input : input.url;
    if (!url.includes('/api/')) return originalFetch(input, init);
    const parsed = new URL(url, window.location.origin);
    const path = parsed.pathname.split('/api/')[1] || '';
    const method = (init.method || 'GET').toUpperCase();
    let body = {};
    if (init.body) {
      try {
        body = JSON.parse(init.body);
      } catch {
        body = {};
      }
    }
    await delay(80);
    try {
      switch (`${method} ${path}`) {
        case 'GET status': {
          const data = status();
          // Mirror the real console: ?events_since=<seq> returns only newer
          // events plus the latest sequence cursor.
          const sinceRaw = parsed.searchParams.get('events_since');
          if (sinceRaw !== null) {
            const since = Number(sinceRaw) || 0;
            data.events = since > state.eventSeq ? [...state.events] : state.events.filter(event => event.seq > since);
            data.events_since = state.eventSeq;
          }
          return json(data);
        }
        case 'GET players':
          return json(playerView());
        case 'GET player-directory': {
          const query = (parsed.searchParams.get('query') || '').trim().toLowerCase();
          const players = state.playerDirectory.filter(entry => {
            if (!query) return true;
            if (entry.uid.toLowerCase().includes(query)) return true;
            if ((entry.name || '').toLowerCase().includes(query)) return true;
            if ((entry.former_names || []).some(name => name.toLowerCase().includes(query))) return true;
            return (entry.addresses || []).some(address => address.toLowerCase().startsWith(query));
          });
          return json({ players, enabled: state.config.player_history !== false });
        }
        case 'POST player-directory/clear':
          state.playerDirectory = [];
          append('设置', '已清空玩家档案历史');
          return json({ ok: true });
        case 'GET diagnostics':
          return json(diagnostics(parsed.searchParams.get('profile_id')));
        case 'GET backup':
          return json(
            backup(
              parsed.searchParams.get('include_password') === 'true',
              parsed.searchParams.get('include_pii') === 'true',
            ),
          );
        case 'GET packs': {
          const id = parsed.searchParams.get('profile_id') || 'default';
          if (!state.packs[id]) state.packs[id] = { dir: `演示/packs/${id}`, packs: [] };
          return json(state.packs[id]);
        }
        case 'POST packs/refresh': {
          const id = body.profile_id || 'default';
          if (!state.packs[id]) state.packs[id] = { dir: `演示/packs/${id}`, packs: [] };
          if (!state.packs[id].packs.some(pack => pack.file.startsWith('demo-extra'))) {
            state.packs[id].packs.push({
              file: 'demo-extra_1.0.0.mcpack',
              name: '演示额外资源包',
              uuid: 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee',
              version: '1.0.0',
              size: 262144,
            });
          }
          return json({ ...state.packs[id], pulled: 1, skipped: 0, removed: [], warnings: [] });
        }
        case 'GET config/schema':
          return json(demoProfileSchema);
        case 'POST config':
          state.config = body.config || state.config;
          append('设置', '设置已保存（演示模式）。');
          return json({ ok: true });
        case 'POST restore':
          state.config = body.config || state.config;
          append('设置', '已从演示备份恢复配置。');
          return json({ ok: true, warnings: [] });
        case 'POST start':
          startAll();
          return json({ ok: true });
        case 'POST stop':
          stopAll();
          return json({ ok: true });
        case 'POST room/start':
          startAccount(Number(body.index));
          return json({ ok: true });
        case 'POST room/stop':
          stopAccount(Number(body.index));
          return json({ ok: true });
        case 'POST room/restart':
          stopAccount(Number(body.index));
          startAccount(Number(body.index));
          return json({ ok: true });
        case 'POST room/auto-friend': {
          const index = Number(body.index);
          if (!state.running.has(index)) throw new Error('房间未运行');
          if (body.enabled) state.autoFriend.add(index);
          else state.autoFriend.delete(index);
          return json({ ok: true, enabled: !!body.enabled });
        }
        case 'POST debug':
          state.config.debug = !!body.enabled;
          return json({ ok: true });
        case 'POST console':
          return json({ OK: true, Output: consoleCommand(body.command) });
        case 'POST exit':
          append('管理员', '演示模式不会真正退出。');
          return json({ ok: true });
        case 'POST session/import': {
          if (state.running.size) return failure('请先停止房间，再添加账号');
          const saved = upsertDemoAccount(body.index, { label: body.label, profile_id: body.profile_id });
          return json({
            ok: true,
            index: saved.index,
            name: saved.account.name,
            uid: saved.account.uid,
            level: saved.account.level,
            platform: 'interop',
            expires_at: future,
            profile_id: saved.account.profile_id,
          });
        }
        case 'POST session/interop-login': {
          if (state.running.size) return failure('请先停止房间，再添加账号');
          if (String(body.email || '').includes('verify') || body.password === '1351') {
            return json({
              status: 'need_verify',
              message: '演示：网易要求完成一次安全验证。',
              verify_url: 'https://example.com/verify',
            });
          }
          const saved = upsertDemoAccount(body.index, {
            email: body.email,
            name: String(body.email || '').split('@')[0],
            label: body.label,
            profile_id: body.profile_id,
          });
          return json({
            ok: true,
            index: saved.index,
            name: saved.account.name,
            uid: saved.account.uid,
            level: saved.account.level,
            platform: 'interop',
            expires_at: future,
            profile_id: saved.account.profile_id,
          });
        }
        case 'POST session/mobile-login': {
          if (state.running.size) return failure('请先停止房间，再添加账号');
          if (String(body.email || '').includes('verify') || body.password === '1351') {
            return json({
              status: 'need_verify',
              message: '演示：网易手游要求完成一次安全验证。',
              verify_url: 'https://example.com/verify',
            });
          }
          const saved = upsertDemoAccount(body.index, {
            email: body.email,
            name: String(body.email || '').split('@')[0],
            label: body.label,
            profile_id: body.profile_id,
          });
          return json({
            ok: true,
            index: saved.index,
            name: saved.account.name,
            uid: saved.account.uid,
            level: saved.account.level,
            platform: 'mobile_netease',
            auth_method: 'mobile_netease',
            expires_at: future,
            profile_id: saved.account.profile_id,
          });
        }
        case 'POST account/password': {
          const index = Number(body.index);
          if (!Number.isInteger(index) || index < 0) return failure('账号序号无效');
          if (String(body.password || '')) state.savedPasswords[index] = String(body.password);
          else delete state.savedPasswords[index];
          return json({ ok: true, saved: !!state.savedPasswords[index] });
        }
        case 'POST account/remove': {
          if (state.running.size) return failure('请先停止房间，再移除账号');
          const removeIndex = Number(body.index);
          state.accounts.splice(removeIndex, 1);
          state.ownedItems?.splice(removeIndex, 1);
          return json({ ok: true });
        }
        case 'POST account/assign-profile': {
          if (state.running.size) return failure('请先停止所有房间，再修改配置方案');
          const account = state.accounts[Number(body.index)];
          if (!account) return failure('账号序号无效');
          if (!state.config.profiles.some(profile => profile.id === body.profile_id)) {
            return failure('选择的配置方案不存在');
          }
          account.profile_id = body.profile_id;
          append('账号', `房间 ${Number(body.index) + 1} 已切换配置方案：${profileOf(account)?.name}`);
          return json({ ok: true, index: Number(body.index), profile_id: body.profile_id });
        }
        case 'POST account/keep-online': {
          const index = Number(body.index);
          const account = state.accounts[index];
          if (!account) return failure('账号序号无效');
          account.keep_online = !!body.enabled;
          append('账号', `房间 ${index + 1} 的在线保活已${account.keep_online ? '开启' : '关闭'}`);
          return json({ ok: true });
        }
        case 'POST account/profile': {
          const account = state.accounts[Number(body.index)];
          if (!account) return failure('账号序号无效');
          return json({ ok: true, name: account.name, uid: account.uid, level: account.level });
        }
        case 'POST account/set-name': {
          if (state.running.size) return failure('请先停止房间，再设置游戏名');
          const account = state.accounts[Number(body.index)];
          if (!account) return failure('账号序号无效');
          const name = String(body.name || '').trim();
          if (!name) return failure('请填写游戏名');
          account.name = name;
          account.profile_error = '';
          append('账号', `演示：房间 ${Number(body.index) + 1} 已设置游戏名 ${name}`);
          return json({
            ok: true,
            index: Number(body.index),
            name,
            uid: account.uid,
            level: account.level,
          });
        }
        case 'GET room/members': {
          const index = Number(parsed.searchParams.get('index'));
          if (!Number.isInteger(index)) return failure('账号序号无效');
          return json({ index, members: roomMembersView(index) });
        }
        case 'POST room/kick-member': {
          const index = Number(body.index);
          const playerId = Number(body.player_id);
          state.waitingMembers = state.waitingMembers.filter(
            member => !(member.room === index + 1 && member.player_id === playerId),
          );
          state.players = state.players.filter(
            player => !(player.room === index + 1 && player.room_player_id === playerId),
          );
          append('控制台', `演示：已请求从房间踢出玩家 ${playerId}`, 'info', index + 1);
          return json({ ok: true, index, player_id: playerId });
        }
        case 'GET account/components/owned': {
          const index = Number(parsed.searchParams.get('index'));
          if (!Number.isInteger(index) || !state.accounts[index]) return failure('账号序号无效');
          return json({
            index,
            components: demoComponents
              .filter(component => (state.ownedItems[index] || new Set()).has(component.item_id))
              .map(minimalComponent),
          });
        }
        case 'GET components/search': {
          const index = Number(parsed.searchParams.get('index'));
          if (!Number.isInteger(index) || !state.accounts[index]) return failure('账号序号无效');
          const keywordRaw = (parsed.searchParams.get('keyword') || '').trim();
          const keyword = keywordRaw.toLowerCase();
          const firstType = Number(parsed.searchParams.get('first_type') || 0);
          const offset = Math.max(0, Number(parsed.searchParams.get('offset') || 0));
          const length = Math.min(50, Math.max(1, Number(parsed.searchParams.get('length') || 20)));
          if (/^\d+$/.test(keywordRaw)) {
            const normalize = value => {
              const text = String(value || '').replace(/^0+/, '');
              return text || '0';
            };
            const match = demoComponents.find(
              component =>
                component.item_id === keywordRaw ||
                (component.normal_number && normalize(component.normal_number) === normalize(keywordRaw)) ||
                (component.vanity_number && normalize(component.vanity_number) === normalize(keywordRaw)),
            );
            return json({
              index,
              exact: true,
              total: match ? 1 : 0,
              components: match ? [match] : [],
            });
          }
          let items = demoComponents;
          if (firstType) items = items.filter(component => component.first_type === firstType);
          if (keyword) {
            items = items.filter(component =>
              `${component.name} ${component.developer}`.toLowerCase().includes(keyword),
            );
          }
          return json({ index, total: items.length, components: items.slice(offset, offset + length) });
        }
        case 'GET components/detail': {
          const index = Number(parsed.searchParams.get('index'));
          if (!Number.isInteger(index) || !state.accounts[index]) return failure('账号序号无效');
          const ids = (parsed.searchParams.get('ids') || '').split(',').filter(Boolean);
          return json({
            index,
            components: demoComponents.filter(component => ids.includes(component.item_id)),
          });
        }
        case 'GET components/developers': {
          const index = Number(parsed.searchParams.get('index'));
          if (!Number.isInteger(index) || !state.accounts[index]) return failure('账号序号无效');
          const keyword = (parsed.searchParams.get('keyword') || '').trim().toLowerCase();
          const offset = Math.max(0, Number(parsed.searchParams.get('offset') || 0));
          const length = Math.min(50, Math.max(1, Number(parsed.searchParams.get('length') || 30)));
          const names = [...new Set(demoComponents.map(component => component.developer))];
          let developers = names.map(name => ({ developer_id: name, name, avatar_url: '' }));
          if (keyword) developers = developers.filter(developer => developer.name.toLowerCase().includes(keyword));
          return json({
            index,
            total: developers.length,
            developers: developers.slice(offset, offset + length),
          });
        }
        case 'GET components/developer-items': {
          const index = Number(parsed.searchParams.get('index'));
          if (!Number.isInteger(index) || !state.accounts[index]) return failure('账号序号无效');
          const developerID = parsed.searchParams.get('developer_id') || '';
          const firstType = Number(parsed.searchParams.get('first_type') || 0);
          const offset = Math.max(0, Number(parsed.searchParams.get('offset') || 0));
          const length = Math.min(50, Math.max(1, Number(parsed.searchParams.get('length') || 20)));
          let items = demoComponents.filter(
            component =>
              component.developer === developerID && (component.first_type === 2 || component.first_type === 3),
          );
          if (firstType) items = items.filter(component => component.first_type === firstType);
          return json({
            index,
            total: items.length,
            components: items.slice(offset, offset + length).map(minimalComponent),
          });
        }
        case 'POST account/components/claim': {
          const index = Number(body.index);
          if (!Number.isInteger(index) || !state.accounts[index]) return failure('账号序号无效');
          const component = demoComponents.find(item => item.item_id === String(body.item_id));
          if (!component) return failure('组件不存在');
          if (component.diamond !== 0) return failure('只支持领取免费组件');
          if (!state.ownedItems[index]) state.ownedItems[index] = new Set();
          state.ownedItems[index].add(component.item_id);
          append('账号', `演示：已免费领取组件 ${component.name}`, 'info', index + 1);
          return json({
            ok: true,
            claim: { item_id: component.item_id, name: component.name, confirmed: true },
          });
        }
        case 'GET account/password': {
          const index = Number(parsed.searchParams.get('index'));
          if (!Number.isInteger(index)) return failure('账号序号无效');
          // Only the saved flag is returned; the plaintext never leaves the server.
          return json({ saved: !!state.savedPasswords[index] });
        }
        case 'GET social/profile': {
          const index = Number(parsed.searchParams.get('index'));
          const account = state.accounts[index];
          if (!account) return failure('账号序号无效');
          return json({
            profile: {
              name: account.name,
              uid: account.uid,
              level: account.level,
              signature: index === 0 ? '今晚继续挖矿 (｡•ᴗ•｡)' : '',
              head_image: '',
              frame_id: index === 0 ? '1001' : '',
              data_visible: { 10: true },
            },
          });
        }
        case 'GET social/friends': {
          const index = Number(parsed.searchParams.get('index'));
          if (!Number.isInteger(index)) return failure('账号序号无效');
          return json({ friends: state.socialFriends });
        }
        case 'GET social/groups': {
          const index = Number(parsed.searchParams.get('index'));
          if (!Number.isInteger(index)) return failure('账号序号无效');
          return json({ groups: state.socialGroups });
        }
        case 'GET social/friend/search': {
          const q = String(parsed.searchParams.get('q') || '')
            .trim()
            .toLowerCase();
          const role = String(parsed.searchParams.get('role_id') || '').trim();
          if (!q && !role) return failure('请输入玩家名称或角色 ID');
          const results = state.socialFriends.filter(
            friend =>
              (!q || `${friend.name} ${friend.uid}`.toLowerCase().includes(q)) && (!role || friend.uid === role),
          );
          return json({ friends: results });
        }
        case 'POST social/friend/add': {
          const uid = String(body.friend_uid || '');
          if (!uid) return failure('好友 UID 无效');
          if (!state.socialFriends.some(friend => friend.uid === uid)) {
            state.socialFriends.push({
              uid,
              pe_uid: uid,
              name: `玩家 ${uid}`,
              mark: '',
              group_id: 0,
              avatar_url: '',
              online: false,
            });
          }
          append('社交', `演示：已向 UID ${uid} 发送好友申请`);
          return json({ ok: true });
        }
        case 'POST social/friend/delete': {
          const uid = String(body.friend_uid || '');
          state.socialFriends = state.socialFriends.filter(friend => friend.uid !== uid);
          append('社交', `演示：已删除好友 UID ${uid}`);
          return json({ ok: true });
        }
        case 'POST social/friend/mark': {
          const uid = String(body.friend_uid || '');
          const friend = state.socialFriends.find(item => item.uid === uid);
          if (!friend) return failure('未找到好友');
          friend.mark = String(body.mark || '');
          return json({ ok: true });
        }
        case 'POST social/group/add': {
          const name = String(body.name || '').trim();
          if (!name) return failure('请输入分组名称');
          const id = Math.max(0, ...state.socialGroups.map(group => group.id)) + 1;
          state.socialGroups.push({ id, name });
          return json({ ok: true, group_id: id });
        }
        case 'POST social/group/edit': {
          const id = Number(body.group_id);
          const group = state.socialGroups.find(item => item.id === id);
          if (!group) return failure('未找到分组');
          group.name = String(body.name || group.name);
          const add = (body.add_uids || []).map(String);
          const remove = (body.remove_uids || []).map(String);
          for (const friend of state.socialFriends) {
            if (add.includes(friend.uid)) friend.group_id = id;
            if (remove.includes(friend.uid)) friend.group_id = 0;
          }
          return json({ ok: true });
        }
        case 'POST social/group/delete': {
          const id = Number(body.group_id);
          state.socialGroups = state.socialGroups.filter(group => group.id !== id);
          for (const friend of state.socialFriends) {
            if (friend.group_id === id) friend.group_id = 0;
          }
          return json({ ok: true });
        }
        case 'POST social/profile/signature':
        case 'POST social/profile/avatar':
        case 'POST social/profile/head-frame':
        case 'POST social/profile/visible':
          append('社交', '演示：资料修改已提交');
          return json({ ok: true });
        case 'GET friends/list': {
          return json({ index: Number(parsed.searchParams.get('index')), friends: state.socialFriends });
        }
        case 'GET friends': {
          const index = Number(parsed.searchParams.get('index'));
          if (!Number.isInteger(index)) return failure('账号序号无效');
          return json({ index, requests: state.friendRequests });
        }
        case 'POST friend/accept': {
          const uid = String(body.uid || '');
          const request = state.friendRequests.find(item => String(item.uid) === uid);
          if (!request) return failure('未找到好友申请');
          state.friendRequests = state.friendRequests.filter(item => String(item.uid) !== uid);
          append('账号', `演示：已同意 ${request.name} 的好友申请`);
          return json({ ok: true, index: Number(body.index), uid });
        }
        case 'POST player/room-kick': {
          const player = state.players.find(item => item.id === body.target || item.name === body.target);
          if (!player) return failure('未找到玩家');
          if (!player.room_player_id) return failure('玩家还没有房间玩家 ID');
          state.players = state.players.filter(item => item.id !== player.id);
          append('控制台', `演示：已请求从房间踢出玩家 ${player.name || player.id}`, 'info', player.room);
          return json(player);
        }
        case 'POST player/kick': {
          const player = state.players.find(item => item.id === body.target || item.name === body.target);
          if (!player) return failure('未找到玩家');
          state.players = state.players.filter(item => item.id !== player.id);
          append('控制台', `管理员已断开玩家 ${player.name || player.id}`, 'info', player.room);
          return json(player);
        }
        case 'POST player/transfer': {
          const player = state.players.find(item => item.id === body.target || item.name === body.target);
          if (!player) return failure('未找到玩家');
          if (!body.address) return failure('请填写目标地址');
          append('控制台', `已请求玩家 ${player.name} 转服到 ${body.address}`, 'info', player.room);
          return json(player);
        }
        case 'POST admin/password':
          return json({ ok: true });
        case 'POST login':
        case 'POST logout':
          return json({ ok: true });
        default:
          return new Response('演示模式未实现该接口', { status: 404, headers: { 'Content-Type': 'text/plain' } });
      }
    } catch (error) {
      return failure(error.message || '演示操作失败');
    }
  };
}
