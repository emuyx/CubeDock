package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/emuyx/cubedock/internal/config"
)

// getConfigField reads one supported configuration field. Profile fields use
// profiles.<id>.<field>; global fields are plain names.
func getConfigField(cfg config.Config, path string) (string, error) {
	if id, field, ok := splitProfileField(path); ok {
		profile, found := cfg.Profile(id)
		if !found {
			return "", fmt.Errorf("找不到配置方案: %s", id)
		}
		return getProfileField(profile, field)
	}
	switch path {
	case "web_port":
		return strconv.Itoa(cfg.WebPort), nil
	case "lan_access":
		return strconv.FormatBool(cfg.LanAccess), nil
	case "debug":
		return strconv.FormatBool(cfg.Debug), nil
	case "auto_start":
		return strconv.FormatBool(cfg.AutoStart), nil
	case "keep_alive":
		return strconv.FormatBool(cfg.KeepAlive), nil
	case "keep_alive_minutes":
		return strconv.Itoa(cfg.KeepAliveMinutes), nil
	case "keep_online":
		return strconv.FormatBool(cfg.KeepOnlineEnabled()), nil
	case "player_history":
		return strconv.FormatBool(cfg.PlayerHistoryEnabled()), nil
	case "transfer_status_filter":
		return strconv.FormatBool(cfg.TransferStatusFilter), nil
	case "ready_broadcast_seconds":
		return strconv.Itoa(cfg.ReadyBroadcastSeconds), nil
	default:
		return "", fmt.Errorf("未知配置字段: %s", path)
	}
}

func getProfileField(profile config.Profile, field string) (string, error) {
	switch field {
	case "name":
		return profile.Name, nil
	case "connection_mode":
		return profile.ConnectionMode, nil
	case "upstream":
		return profile.Upstream, nil
	case "proxy_protocol_v2":
		return strconv.FormatBool(profile.ProxyProtocolV2), nil
	case "limbo_upstream":
		return profile.LimboUpstream, nil
	case "limbo_packs_dir":
		return profile.LimboPacksDir, nil
	case "limbo_auto_pull_packs":
		return strconv.FormatBool(profile.LimboAutoPullPacks), nil
	case "limbo_form_title":
		return profile.LimboFormTitle, nil
	case "limbo_form_content":
		return profile.LimboFormContent, nil
	case "limbo_form_button":
		return profile.LimboFormButton, nil
	case "transfer_targets":
		if len(profile.TransferTargets) == 0 {
			return "[]", nil
		}
		raw, err := json.Marshal(profile.TransferTargets)
		if err != nil {
			return "", err
		}
		return string(raw), nil
	case "auto_transfer":
		return strconv.FormatBool(profile.EffectiveAutoTransfer()), nil
	case "lobby_protocol_id":
		return strconv.Itoa(int(profile.LobbyProtocolID)), nil
	case "lobby_platform":
		return strconv.Itoa(int(profile.LobbyPlatform)), nil
	case "room_name":
		return profile.RoomName, nil
	case "room_game_version":
		return profile.RoomGameVersion, nil
	case "room_password":
		return profile.RoomPassword, nil
	case "room_tags":
		parts := make([]string, len(profile.RoomTags))
		for index, tag := range profile.RoomTags {
			parts[index] = strconv.Itoa(int(tag))
		}
		return strings.Join(parts, ","), nil
	case "item_ids":
		parts := make([]string, len(profile.ItemIDs))
		for index, id := range profile.ItemIDs {
			parts[index] = strconv.FormatUint(id, 10)
		}
		return strings.Join(parts, ","), nil
	case "min_level":
		return strconv.FormatUint(uint64(profile.MinLevel), 10), nil
	case "max_players":
		return strconv.Itoa(profile.MaxPlayers), nil
	case "friends_only":
		return strconv.FormatBool(profile.EffectivePrivacy() != config.PrivacyEveryone), nil
	case "privacy":
		return strconv.Itoa(int(profile.EffectivePrivacy())), nil
	case "allow_pc":
		return strconv.FormatBool(profile.EffectiveAllowPC()), nil
	case "disallow_pc":
		return strconv.FormatBool(profile.DisallowPC), nil
	case "auto_accept_friends":
		return strconv.FormatBool(profile.AutoAcceptFriends), nil
	case "allow_pvp":
		return strconv.FormatBool(profile.AllowPvP), nil
	case "retry_seconds":
		return strconv.Itoa(profile.RetrySeconds), nil
	case "player_auth":
		return strconv.FormatUint(uint64(profile.EffectivePlayerAuth()), 10), nil
	case "game_type":
		return strconv.Itoa(int(profile.GameType)), nil
	case "ready_broadcast_seconds":
		return strconv.Itoa(profile.ReadyBroadcastSeconds), nil
	case "room_refresh_minutes":
		return strconv.Itoa(profile.RoomRefreshMinutes), nil
	default:
		return "", fmt.Errorf("未知配置方案字段: %s", field)
	}
}

// setConfigField validates and applies one field. The server still validates
// the complete configuration (room must be stopped, ports/limits, etc.).
func setConfigField(cfg *config.Config, path, value string) error {
	if id, field, ok := splitProfileField(path); ok {
		profile := (*config.Profile)(nil)
		for index := range cfg.Profiles {
			if cfg.Profiles[index].ID == id {
				profile = &cfg.Profiles[index]
				break
			}
		}
		if profile == nil {
			return fmt.Errorf("找不到配置方案: %s", id)
		}
		return setProfileField(profile, field, value)
	}
	switch path {
	case "web_port":
		port, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || port < 1024 || port > 65535 {
			return fmt.Errorf("web_port 必须是 1024–65535 的整数")
		}
		if port != cfg.WebPort {
			return fmt.Errorf("控制台端口需关闭程序后在 config.json 修改")
		}
	case "lan_access":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("lan_access: %w", err)
		}
		cfg.LanAccess = parsed
	case "debug":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("debug: %w", err)
		}
		cfg.Debug = parsed
	case "auto_start":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("auto_start: %w", err)
		}
		cfg.AutoStart = parsed
	case "keep_alive":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("keep_alive: %w", err)
		}
		cfg.KeepAlive = parsed
	case "keep_alive_minutes":
		minutes, err := parseConfigInt(value, 5, 1440)
		if err != nil {
			return fmt.Errorf("keep_alive_minutes: %w", err)
		}
		cfg.KeepAliveMinutes = minutes
	case "keep_online":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("keep_online: %w", err)
		}
		cfg.KeepOnline = &parsed
	case "player_history":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("player_history: %w", err)
		}
		cfg.PlayerHistory = &parsed
	case "transfer_status_filter":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("transfer_status_filter: %w", err)
		}
		cfg.TransferStatusFilter = parsed
	case "ready_broadcast_seconds":
		seconds, err := parseConfigInt(value, 1, 300)
		if err != nil {
			return fmt.Errorf("ready_broadcast_seconds: %w", err)
		}
		cfg.ReadyBroadcastSeconds = seconds
	default:
		return fmt.Errorf("未知配置字段: %s", path)
	}
	return nil
}

func setProfileField(profile *config.Profile, field, value string) error {
	switch field {
	case "id":
		return fmt.Errorf("配置方案 ID 不可修改")
	case "name":
		profile.Name = value
	case "connection_mode":
		profile.ConnectionMode = strings.TrimSpace(value)
	case "upstream":
		profile.Upstream = strings.TrimSpace(value)
	case "proxy_protocol_v2":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("proxy_protocol_v2: %w", err)
		}
		profile.ProxyProtocolV2 = parsed
	case "limbo_upstream":
		profile.LimboUpstream = strings.TrimSpace(value)
	case "limbo_packs_dir":
		profile.LimboPacksDir = value
	case "limbo_auto_pull_packs":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("limbo_auto_pull_packs: %w", err)
		}
		profile.LimboAutoPullPacks = parsed
	case "limbo_form_title":
		profile.LimboFormTitle = value
	case "limbo_form_content":
		profile.LimboFormContent = value
	case "limbo_form_button":
		profile.LimboFormButton = value
	case "transfer_targets":
		trimmed := strings.TrimSpace(value)
		if trimmed == "" || trimmed == "[]" {
			profile.TransferTargets = nil
			return nil
		}
		var targets []config.TransferTarget
		decoder := json.NewDecoder(strings.NewReader(trimmed))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&targets); err != nil {
			return fmt.Errorf(`transfer_targets: 需要 JSON 数组，例如 [{"name":"生存服","address":"127.0.0.1:19132"}]`)
		}
		if err := config.ValidateTransferTargets(targets); err != nil {
			return fmt.Errorf("transfer_targets: %w", err)
		}
		profile.TransferTargets = targets
		return nil
	case "auto_transfer":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("auto_transfer: %w", err)
		}
		profile.AutoTransfer = &parsed
	case "lobby_protocol_id":
		protocol, err := parseConfigInt(value, 1, 255)
		if err != nil {
			return fmt.Errorf("lobby_protocol_id: %w", err)
		}
		profile.LobbyProtocolID = uint8(protocol)
	case "lobby_platform":
		platform, err := parseConfigInt(value, 0, 2)
		if err != nil {
			return fmt.Errorf("lobby_platform: %w", err)
		}
		profile.LobbyPlatform = uint8(platform)
	case "room_name":
		profile.RoomName = value
	case "room_game_version":
		profile.RoomGameVersion = strings.TrimSpace(value)
	case "room_password":
		value = strings.TrimSpace(value)
		if value != "" && !isSixDigitPassword(value) {
			return fmt.Errorf("room_password 应为 6 位数字，留空表示不设密码")
		}
		profile.RoomPassword = value
	case "room_tags":
		tags, err := parseConfigTags(value)
		if err != nil {
			return err
		}
		profile.RoomTags = tags
	case "item_ids":
		ids, err := parseConfigItemIDs(value)
		if err != nil {
			return err
		}
		profile.ItemIDs = ids
	case "min_level":
		level, err := parseConfigInt(value, 0, 1000)
		if err != nil {
			return fmt.Errorf("min_level: %w", err)
		}
		profile.MinLevel = uint32(level)
	case "max_players":
		players, err := parseConfigInt(value, 2, 10)
		if err != nil {
			return fmt.Errorf("max_players: %w", err)
		}
		profile.MaxPlayers = players
	case "friends_only":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("friends_only: %w", err)
		}
		profile.FriendsOnly = parsed
		privacy := config.PrivacyEveryone
		if parsed {
			privacy = config.PrivacyFriends
		}
		profile.Privacy = &privacy
	case "privacy":
		privacy, err := parseConfigInt(value, 0, 2)
		if err != nil {
			return fmt.Errorf("privacy: %w", err)
		}
		parsed := uint8(privacy)
		profile.Privacy = &parsed
		profile.FriendsOnly = parsed != config.PrivacyEveryone
	case "allow_pc":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("allow_pc: %w", err)
		}
		profile.DisallowPC = !parsed
	case "disallow_pc":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("disallow_pc: %w", err)
		}
		profile.DisallowPC = parsed
	case "auto_accept_friends":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("auto_accept_friends: %w", err)
		}
		profile.AutoAcceptFriends = parsed
	case "allow_pvp":
		parsed, err := parseConfigBool(value)
		if err != nil {
			return fmt.Errorf("allow_pvp: %w", err)
		}
		profile.AllowPvP = parsed
	case "retry_seconds":
		seconds, err := parseConfigInt(value, 5, 300)
		if err != nil {
			return fmt.Errorf("retry_seconds: %w", err)
		}
		profile.RetrySeconds = seconds
	case "player_auth":
		auth, err := parseConfigInt(value, 0, 2)
		if err != nil {
			return fmt.Errorf("player_auth: %w", err)
		}
		parsed := uint32(auth)
		profile.PlayerAuth = &parsed
	case "game_type":
		gameType, err := parseConfigInt(value, 0, 2)
		if err != nil {
			return fmt.Errorf("game_type: %w", err)
		}
		profile.GameType = uint8(gameType)
	case "ready_broadcast_seconds":
		seconds, err := parseConfigInt(value, 0, 300)
		if err != nil {
			return fmt.Errorf("ready_broadcast_seconds: %w", err)
		}
		profile.ReadyBroadcastSeconds = seconds
	case "room_refresh_minutes":
		minutes, err := parseConfigInt(value, 0, 1440)
		if err != nil {
			return fmt.Errorf("room_refresh_minutes: %w", err)
		}
		profile.RoomRefreshMinutes = minutes
	default:
		return fmt.Errorf("未知配置方案字段: %s", field)
	}
	return nil
}

func splitProfileField(path string) (string, string, bool) {
	parts := strings.Split(path, ".")
	if len(parts) < 3 || parts[0] != "profiles" {
		return "", "", false
	}
	return parts[1], strings.Join(parts[2:], "."), true
}

func parseConfigBool(value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes", "on":
		return true, nil
	case "false", "0", "no", "off":
		return false, nil
	default:
		return false, fmt.Errorf("需要布尔值（true/false/1/0/yes/no）")
	}
}

func parseConfigInt(value string, minimum, maximum int) (int, error) {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0, fmt.Errorf("需要整数")
	}
	if parsed < minimum || parsed > maximum {
		return 0, fmt.Errorf("必须在 %d–%d 之间", minimum, maximum)
	}
	return parsed, nil
}

func parseConfigTags(value string) (config.RoomTags, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.EqualFold(trimmed, "none") || trimmed == "[]" {
		return nil, nil
	}
	trimmed = strings.NewReplacer(",", " ", ";", " ").Replace(trimmed)
	fields := strings.Fields(trimmed)
	tags := make(config.RoomTags, 0, len(fields))
	for _, field := range fields {
		parsed, err := strconv.Atoi(field)
		if err != nil || parsed < 0 || parsed > 255 {
			return nil, fmt.Errorf("房间标签必须是 0–255 的整数: %s", field)
		}
		tags = append(tags, uint8(parsed))
	}
	if len(tags) > 2 {
		return nil, fmt.Errorf("房间标签最多选择 2 个")
	}
	return tags, nil
}

// parseConfigItemIDs parses the room component list. Ids are 64-bit values and
// at most eight may be configured; an empty value clears the list.
func parseConfigItemIDs(value string) (config.ItemIDs, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.EqualFold(trimmed, "none") || trimmed == "[]" {
		return nil, nil
	}
	trimmed = strings.NewReplacer(",", " ", ";", " ").Replace(trimmed)
	fields := strings.Fields(trimmed)
	ids := make(config.ItemIDs, 0, len(fields))
	seen := make(map[uint64]bool, len(fields))
	for _, field := range fields {
		parsed, err := strconv.ParseUint(field, 10, 64)
		if err != nil || parsed == 0 {
			return nil, fmt.Errorf("组件 ID 必须是正整数: %s", field)
		}
		if seen[parsed] {
			continue
		}
		seen[parsed] = true
		ids = append(ids, parsed)
	}
	if len(ids) > 8 {
		return nil, fmt.Errorf("房间组件最多选择 8 个")
	}
	return ids, nil
}

func isSixDigitPassword(value string) bool {
	if len(value) != 6 {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}
