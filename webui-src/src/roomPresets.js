// Official built-in room names/tags. Keep this list in sync with the NetEase
// client and the backend validation; the profile editor and the online room
// settings dialog both import it.
export const ROOM_TAGS = ['生存', '创造', '冒险', '模拟', '动作', '建筑', '竞技', '休闲'];
export const MAX_ROOM_TAGS = 2;
export const BUILT_IN_ROOM_NAME = '来和我一起玩吧！';
export const ROOM_NAME_SUGGESTIONS = [
  '来和我一起玩吧！',
  '一起玩生存',
  '一起做建筑',
  '自由创造',
  '探索冒险',
  '动作游戏爱好者',
  '精美建筑欣赏',
  '交个新朋友',
  '寻找通关搭档',
  '寻找跑酷达人',
  '来跟我PK吧',
  '有人来挑战我吗？',
  '来一场速度比拼！',
  '轻松休闲，快乐游戏',
  '一起聊聊天吧',
];

export function randomRoomName() {
  return ROOM_NAME_SUGGESTIONS[Math.floor(Math.random() * ROOM_NAME_SUGGESTIONS.length)];
}
