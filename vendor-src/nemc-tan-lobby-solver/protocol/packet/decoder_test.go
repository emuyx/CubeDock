package packet

import (
	"bytes"
	"encoding/binary"
	"testing"
)

type fakePacketReader struct{ data []byte }

func (r *fakePacketReader) Read([]byte) (int, error) { return 0, nil }

func (r *fakePacketReader) ReadPacket() ([]byte, error) { return r.data, nil }

func TestDecoderSkipsLoginAndPerformanceDecryption(t *testing.T) {
	key := bytes.Repeat([]byte{0x5a}, 32)
	encryption, err := newEncrypt(key, key)
	if err != nil {
		t.Fatal(err)
	}
	performance := []byte{0x00, 0x15, 0x03, 0x04} // ID 21 + owner_ping/perf_lv
	batch := append(append([]byte{}, header...), performance...)
	decoder, err := NewDecoder(&fakePacketReader{data: batch})
	if err != nil {
		t.Fatal(err)
	}
	decoder.encrypt = encryption
	decoded, err := decoder.Decode()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded, performance) {
		t.Fatalf("performance packet was decrypted: %x", decoded)
	}
}

func TestDecoderDecryptsRegularPackets(t *testing.T) {
	key := bytes.Repeat([]byte{0x5a}, 32)
	encryption, err := newEncrypt(key, key)
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte{0x00, 0x04, 0x01, 0x02} // ID 4 (NEW_GUEST) + payload
	batch := append(append([]byte{}, header...), encryption.encrypt(append([]byte(nil), plain...))...)
	decoder, err := NewDecoder(&fakePacketReader{data: batch})
	if err != nil {
		t.Fatal(err)
	}
	decoder.encrypt = encryption
	decoded, err := decoder.Decode()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded, plain) {
		t.Fatalf("decoded = %x, want %x", decoded, plain)
	}
}

func TestServerPoolHasRoomInfoAndPerformance(t *testing.T) {
	pool := NewServerPool()
	if _, ok := pool[IDTanUpdateRoomInfoResponse]; !ok {
		t.Fatal("server pool is missing UPDATE_ROOMINFO(15)")
	}
	if _, ok := pool[IDTanUpdateRoomPerformance]; !ok {
		t.Fatal("server pool is missing UPDATE_PERFORMANCE(21)")
	}
	if got := binary.BigEndian.Uint16([]byte{0x00, 0x15}); got != IDTanUpdateRoomPerformance {
		t.Fatalf("performance constant = %d", got)
	}
}
