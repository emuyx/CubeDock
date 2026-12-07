package core

import (
	"reflect"
	"testing"

	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/room"
)

func TestAutoFriendCandidatesSkipsFriendsOwnerAndSent(t *testing.T) {
	members := []room.RoomMember{
		{PlayerID: 1},          // cloud friend (raw)
		{PlayerID: 2},          // cloud friend (PE low31)
		{PlayerID: 3},          // owner
		{PlayerID: 4},          // already sent this room session
		{PlayerID: 0},          // unknown player id
		{PlayerID: 6},          // needs a request
		{PlayerID: 2147483655}, // raw UID 0x80000007; cloud friend PEUID 7
		{PlayerID: 8},          // needs a request
	}
	friends := []netease.Friend{
		{UID: 1},
		{UID: 2, PEUID: 2},
		{UID: 7, PEUID: 7},
	}
	sent := map[uint32]bool{4: true}
	got := autoFriendCandidates(members, friends, 3, sent)
	want := []uint32{6, 8}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates = %v, want %v", got, want)
	}
}

func TestAutoFriendCandidatesWithoutCloudListReturnsAll(t *testing.T) {
	members := []room.RoomMember{{PlayerID: 10}, {PlayerID: 11}}
	got := autoFriendCandidates(members, nil, 99, nil)
	want := []uint32{10, 11}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates = %v, want %v", got, want)
	}
}
