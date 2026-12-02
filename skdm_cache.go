package whatsmeow

import (
	"hash/maphash"
	"slices"
	"sync"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// skdmCache mengingat perangkat mana yang sudah menerima sender key kita per
// grup, supaya kiriman grup berikutnya hanya mengenkripsi SKDM untuk perangkat
// baru, bukan untuk seluruh anggota. Upstream mengenkripsi untuk semua
// perangkat di SETIAP pesan grup: grup 500 orang = ~1000 enkripsi Signal plus
// tulisan session/identity ke DB per pesan. Klien resmi dan Baileys
// ("sender-key-memory") hanya mengirim ke yang belum punya.
//
// Identitas pengguna berubah = catatannya dibuang (forgetUser). Perangkat yang
// tetap gagal mendekripsi mengirim retry receipt, dan handleRetryReceipt
// menyertakan SKDM. Entri hangus sesudah skdmCacheTTL sebagai jaring pengaman;
// restart = semua perangkat dikirimi ulang sekali.
//
// ponytail: memori replica saja, kunci = hash 64-bit nomor/LID pengguna
// (tabrakan = satu perangkat terlewat, dipulihkan retry receipt).
type skdmCache struct {
	mu     sync.Mutex
	seed   maphash.Seed
	groups map[types.JID]*skdmEntry
	stores int
}

type skdmEntry struct {
	keyID   uint32
	created time.Time
	users   map[uint64][]uint16 // hash(User) -> device id yang sudah punya key
}

const skdmCacheTTL = 12 * time.Hour

func (c *skdmCache) live(e *skdmEntry, keyID uint32) bool {
	return e != nil && e.keyID == keyID && time.Since(e.created) <= skdmCacheTTL
}

// filter mengembalikan perangkat yang BELUM punya sender key keyID untuk grup.
func (c *skdmCache) filter(group types.JID, keyID uint32, devices []types.JID) []types.JID {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.groups[group]
	if !c.live(e, keyID) {
		return devices
	}
	out := make([]types.JID, 0, len(devices))
	for _, d := range devices {
		if !slices.Contains(e.users[maphash.String(c.seed, d.User)], d.Device) {
			out = append(out, d)
		}
	}
	return out
}

// mark mencatat perangkat yang baru saja menerima SKDM (sesudah kiriman sukses).
func (c *skdmCache) mark(group types.JID, keyID uint32, devices []types.JID) {
	if len(devices) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.groups == nil {
		c.groups = make(map[types.JID]*skdmEntry)
		c.seed = maphash.MakeSeed()
	}
	e := c.groups[group]
	if !c.live(e, keyID) {
		e = &skdmEntry{keyID: keyID, created: time.Now(), users: make(map[uint64][]uint16, len(devices))}
		c.groups[group] = e
	}
	for _, d := range devices {
		h := maphash.String(c.seed, d.User)
		if !slices.Contains(e.users[h], d.Device) {
			e.users[h] = append(e.users[h], d.Device)
		}
	}
	c.stores++
	if c.stores%256 == 0 {
		for g, ge := range c.groups {
			if time.Since(ge.created) > skdmCacheTTL {
				delete(c.groups, g)
			}
		}
	}
}

// forgetUser membuang catatan semua perangkat milik user (identitasnya
// berubah: session lama dihapus, perangkatnya butuh SKDM baru).
func (c *skdmCache) forgetUser(users ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.groups == nil {
		return
	}
	for _, u := range users {
		if u == "" {
			continue
		}
		h := maphash.String(c.seed, u)
		for _, e := range c.groups {
			delete(e.users, h)
		}
	}
}

// forgetUserIn membuang catatan user di satu grup saja (retry receipt).
func (c *skdmCache) forgetUserIn(group types.JID, users ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.groups[group]
	if e == nil {
		return
	}
	for _, u := range users {
		if u != "" {
			delete(e.users, maphash.String(c.seed, u))
		}
	}
}
