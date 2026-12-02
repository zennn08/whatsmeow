package whatsmeow

import (
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func TestSKDMCache(t *testing.T) {
	var c skdmCache
	g := types.NewJID("123", types.GroupServer)
	a0 := types.JID{User: "111", Server: types.HiddenUserServer}
	a1 := types.JID{User: "111", Device: 1, Server: types.HiddenUserServer}
	b0 := types.JID{User: "222", Server: types.HiddenUserServer}
	all := []types.JID{a0, a1, b0}

	if got := c.filter(g, 7, all); len(got) != 3 {
		t.Fatalf("cache kosong harus mengembalikan semua, dapat %v", got)
	}
	c.mark(g, 7, []types.JID{a0, b0}) // a1 gagal dienkripsi
	if got := c.filter(g, 7, all); len(got) != 1 || got[0] != a1 {
		t.Fatalf("hanya a1 yang belum punya key, dapat %v", got)
	}
	if got := c.filter(g, 8, all); len(got) != 3 {
		t.Fatalf("key berganti = kirim ulang semua, dapat %v", got)
	}
	c.mark(g, 7, []types.JID{a1})
	c.forgetUserIn(g, "222")
	if got := c.filter(g, 7, all); len(got) != 1 || got[0] != b0 {
		t.Fatalf("retry dari 222 = b0 dikirimi lagi, dapat %v", got)
	}
	c.mark(g, 7, []types.JID{b0})
	c.forgetUser("111", "")
	if got := c.filter(g, 7, all); len(got) != 2 {
		t.Fatalf("identitas 111 berubah = a0 dan a1 dikirimi lagi, dapat %v", got)
	}
}
