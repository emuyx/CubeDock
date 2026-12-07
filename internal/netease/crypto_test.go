package netease

import (
	"bytes"
	"crypto/aes"
	"testing"
)

func decryptECB(data, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(data))
	for offset := 0; offset < len(data); offset += aes.BlockSize {
		block.Decrypt(out[offset:offset+aes.BlockSize], data[offset:offset+aes.BlockSize])
	}
	padding := int(out[len(out)-1])
	return out[:len(out)-padding], nil
}

func TestAESECBPadsAndReverses(t *testing.T) {
	key := md5Token("token")
	plain := []byte("hello")
	sealed, err := aesECBEncrypt(plain, key)
	if err != nil {
		t.Fatal(err)
	}
	if len(sealed)%aes.BlockSize != 0 {
		t.Fatalf("sealed length = %d", len(sealed))
	}
	opened, err := decryptECB(sealed, key)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(opened, plain) {
		t.Fatalf("round trip = %q", opened)
	}
	if _, err := aesECBEncrypt(plain, []byte("short")); err == nil {
		t.Fatal("short AES key accepted")
	}
}

func TestDeriveRoomAuth(t *testing.T) {
	random := bytes.NewReader(bytes.Repeat([]byte{1}, 33))
	server := TransferServer{
		IP: "127.0.0.1", SignalWebPort: 18080, Ports: []int{19132, 19133},
	}
	auth, err := DeriveRoomAuth(7, "Bot", "0123456789abcdef", server, random)
	if err != nil {
		t.Fatal(err)
	}
	if auth.RaknetAddress != "127.0.0.1:19133" || auth.SignalingAddress != "127.0.0.1:18080" {
		t.Fatalf("addresses = %s / %s", auth.RaknetAddress, auth.SignalingAddress)
	}
	if len(auth.EncryptKey) != 32 || len(auth.DecryptKey) != 32 ||
		len(auth.RaknetRand) != 16 || len(auth.SignalingSeed) != 16 {
		t.Fatalf("material sizes = %+v", auth)
	}
	if !bytes.Equal(auth.EncryptKey[:16], auth.DecryptKey[16:]) {
		t.Fatal("token half of the key pair does not match")
	}
	if err := ValidateRoomAuth(auth); err != nil {
		t.Fatal(err)
	}
}

func TestSelectTransferServerFiltersUnusableEntries(t *testing.T) {
	servers := []TransferServer{
		{IP: "", SignalWebPort: 1, Ports: []int{1}},
		{IP: "1.2.3.4", SignalWebPort: 0, Ports: []int{1}},
		{IP: "1.2.3.4", SignalWebPort: 1, Ports: nil},
		{IP: "5.6.7.8", ServerType: "dockerB", SignalWebPort: 18080, Ports: []int{19132}},
	}
	selected, err := SelectTransferServer(servers, bytes.NewReader([]byte{0}))
	if err != nil {
		t.Fatal(err)
	}
	if selected.IP != "5.6.7.8" {
		t.Fatalf("selected = %+v", selected)
	}
	preferred, err := SelectTransferServer([]TransferServer{
		{IP: "1.1.1.1", ServerType: "dockerA", SignalWebPort: 8899, Ports: []int{10000}},
		{IP: "2.2.2.2", ServerType: "dockerB", SignalWebPort: 8900, Ports: []int{10008}},
	}, bytes.NewReader([]byte{0}))
	if err != nil {
		t.Fatal(err)
	}
	if preferred.ServerType != "dockerB" {
		t.Fatalf("preferred = %+v", preferred)
	}
	if _, err := SelectTransferServer(servers[:3], bytes.NewReader([]byte{0})); err == nil {
		t.Fatal("unusable list accepted")
	}
}

func TestSelectTransferServerStatusFilter(t *testing.T) {
	servers := []TransferServer{
		{IP: "1.1.1.1", ServerType: "dockerA", SignalWebPort: 8899, Ports: []int{10000}, Status: 1},
		{IP: "2.2.2.2", ServerType: "dockerB", SignalWebPort: 8900, Ports: []int{10008}, Status: 1},
		{IP: "3.3.3.3", ServerType: "dockerA", SignalWebPort: 8899, Ports: []int{10001}, Status: 3},
	}
	// Default: dockerB preference stays even when its status is not 3.
	selected, err := SelectTransferServerWithStatus(servers, bytes.NewReader([]byte{0}), false)
	if err != nil {
		t.Fatal(err)
	}
	if selected.IP != "2.2.2.2" {
		t.Fatalf("unfiltered selected = %+v", selected)
	}
	// Filter enabled: keep the verified dockerB node. The old "non-dockerB
	// status3 does not relay SAY_READY" rationale is superseded by the 2s
	// broadcast fix; broader status3 selection still awaits a real A/B test.
	selected, err = SelectTransferServerWithStatus(servers, bytes.NewReader([]byte{0}), true)
	if err != nil {
		t.Fatal(err)
	}
	if selected.IP != "2.2.2.2" {
		t.Fatalf("filtered selected = %+v", selected)
	}
	// dockerB is still preferred inside the status==3 set.
	withActiveDockerB := append(append([]TransferServer(nil), servers...),
		TransferServer{IP: "4.4.4.4", ServerType: "dockerB", SignalWebPort: 8900, Ports: []int{10009}, Status: 3})
	selected, err = SelectTransferServerWithStatus(withActiveDockerB, bytes.NewReader([]byte{0}), true)
	if err != nil {
		t.Fatal(err)
	}
	if selected.IP != "4.4.4.4" {
		t.Fatalf("active dockerB selected = %+v", selected)
	}
	// No status==3 node: fall back to the existing dockerB preference.
	fallback := []TransferServer{
		{IP: "5.5.5.5", ServerType: "dockerA", SignalWebPort: 8899, Ports: []int{10002}, Status: 1},
		{IP: "6.6.6.6", ServerType: "dockerB", SignalWebPort: 8900, Ports: []int{10010}, Status: 1},
	}
	selected, err = SelectTransferServerWithStatus(fallback, bytes.NewReader([]byte{0}), true)
	if err != nil {
		t.Fatal(err)
	}
	if selected.IP != "6.6.6.6" {
		t.Fatalf("fallback selected = %+v", selected)
	}
}
