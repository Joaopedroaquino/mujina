package mask

import (
	"encoding/hex"
	"math/rand/v2"
	"net/netip"
	"strings"
)

// UUID makes a random one, of the kind that says nothing about when or where it was made.
func (m *Masker) UUID(s string) string {
	return m.once("uuid", s, func(r *rand.Rand) string {
		b := random(r, 16)
		b[6] = b[6]&0x0f | 0x40
		b[8] = b[8]&0x3f | 0x80
		h := hex.EncodeToString(b)
		return strings.Join([]string{h[:8], h[8:12], h[12:16], h[16:20], h[20:]}, "-")
	})
}

// Network makes an address that only exists inside private networks.
func (m *Masker) Network(s string) string {
	return m.once("network", s, func(r *rand.Rand) string {
		text, bits, whole := strings.Cut(s, "/")
		from, err := netip.ParseAddr(text)
		if err != nil {
			return "10.0.0.1"
		}
		b := random(r, from.BitLen()/8)
		b[0] = 10
		if from.Is6() {
			b[0] = 0xfd
		}
		to, _ := netip.AddrFromSlice(b)
		if !whole {
			return to.String()
		}
		// The address of a network ends in zeros, and some types refuse one that does not.
		if p, err := netip.ParsePrefix(s); err == nil && p.Masked() == p {
			return netip.PrefixFrom(to, p.Bits()).Masked().String()
		}
		return to.String() + "/" + bits
	})
}

// Hardware makes an address from the range that was left for people to make up their own.
func (m *Masker) Hardware(s string) string {
	return m.once("hardware", s, func(r *rand.Rand) string {
		b := random(r, strings.Count(s, ":")+1)
		b[0] = 2
		pairs := make([]string, len(b))
		for i := range b {
			pairs[i] = hex.EncodeToString(b[i : i+1])
		}
		return strings.Join(pairs, ":")
	})
}

func random(r *rand.Rand, size int) []byte {
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(r.UintN(256))
	}
	return b
}
