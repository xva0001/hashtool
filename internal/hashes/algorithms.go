package hashes

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"hash"
	"hash/adler32"
	"hash/crc32"
	"hash/fnv"

	"github.com/OneOfOne/xxhash"
	"github.com/zeebo/blake3"
	"github.com/zeebo/xxh3"
	"golang.org/x/crypto/blake2b"
	"golang.org/x/crypto/ripemd160"
	"golang.org/x/crypto/sha3"

	"hashtool/internal/blake2s"
)

var specs = buildSpecs()
var byName map[string]Spec

func init() {
	byName = make(map[string]Spec)
	for _, spec := range specs {
		names := append([]string{spec.ID}, spec.Aliases...)
		for _, name := range names {
			key := normalizeName(name)
			if existing, ok := byName[key]; ok && existing.ID != spec.ID {
				panic(fmt.Sprintf("hashes: ambiguous alias %q for %s and %s", name, existing.ID, spec.ID))
			}
			byName[key] = spec
		}
	}
}

func buildSpecs() []Spec {
	specs := make([]Spec, 0, 34)

	add := func(id, display string, category Category, security Security, size int, aliases []string, factory func() (Hasher, error)) {
		specs = append(specs, Spec{
			ID:          id,
			DisplayName: display,
			Category:    category,
			Security:    security,
			Size:        size,
			Aliases:     aliases,
			new:         factory,
		})
	}
	addHash := func(id, display string, category Category, security Security, size int, aliases []string, newHash func() hash.Hash) {
		add(id, display, category, security, size, aliases, fromHash(newHash))
	}

	// SHA-2
	addHash("sha224", "SHA-224", CategorySHA2, SecuritySecure, 28, []string{"sha2-224"}, sha256.New224)
	addHash("sha256", "SHA-256", CategorySHA2, SecuritySecure, 32, []string{"sha2-256"}, sha256.New)
	addHash("sha384", "SHA-384", CategorySHA2, SecuritySecure, 48, []string{"sha2-384"}, sha512.New384)
	addHash("sha512", "SHA-512", CategorySHA2, SecuritySecure, 64, []string{"sha2-512"}, sha512.New)
	addHash("sha512-224", "SHA-512/224", CategorySHA2, SecuritySecure, 28, []string{"sha2-512-224"}, sha512.New512_224)
	addHash("sha512-256", "SHA-512/256", CategorySHA2, SecuritySecure, 32, []string{"sha2-512-256"}, sha512.New512_256)

	// SHA-3
	addHash("sha3-224", "SHA3-224", CategorySHA3, SecuritySecure, 28, nil, sha3.New224)
	addHash("sha3-256", "SHA3-256", CategorySHA3, SecuritySecure, 32, nil, sha3.New256)
	addHash("sha3-384", "SHA3-384", CategorySHA3, SecuritySecure, 48, nil, sha3.New384)
	addHash("sha3-512", "SHA3-512", CategorySHA3, SecuritySecure, 64, nil, sha3.New512)

	// SHAKE. SHAKE is an XOF, so every canonical name includes its output size.
	addSHAKE := func(id, display string, size int, shake128 bool) {
		newShake := sha3.NewShake256
		if shake128 {
			newShake = sha3.NewShake128
		}
		add(id, display, CategorySHAKE, SecuritySecure, size, nil, fromSHAKE(newShake, size))
	}
	addSHAKE("shake128-128", "SHAKE128-128", 16, true)
	addSHAKE("shake128-256", "SHAKE128-256", 32, true)
	addSHAKE("shake256-256", "SHAKE256-256", 32, false)
	addSHAKE("shake256-512", "SHAKE256-512", 64, false)

	// BLAKE2b
	addBLAKE2b := func(size int, display string) {
		id := fmt.Sprintf("blake2b-%d", size*8)
		var aliases []string
		if size == 64 {
			aliases = []string{"blake2b"}
		}
		add(id, display, CategoryBLAKE2, SecuritySecure, size, aliases, func() (Hasher, error) {
			h, err := blake2b.New(size, nil)
			if err != nil {
				return nil, err
			}
			return &hashAdapter{h: h}, nil
		})
	}
	addBLAKE2b(32, "BLAKE2b-256")
	addBLAKE2b(48, "BLAKE2b-384")
	addBLAKE2b(64, "BLAKE2b-512")

	// BLAKE2s. The standard x/crypto API only exposes unkeyed BLAKE2s-256;
	// the local blake2s package exposes the RFC 7693 size parameter.
	addBLAKE2s := func(size int) {
		id := fmt.Sprintf("blake2s-%d", size*8)
		var aliases []string
		if size == 32 {
			aliases = []string{"blake2s"}
		}
		add(id, fmt.Sprintf("BLAKE2s-%d", size*8), CategoryBLAKE2, SecuritySecure, size, aliases, func() (Hasher, error) {
			h, err := blake2s.New(size)
			if err != nil {
				return nil, err
			}
			return &hashAdapter{h: h}, nil
		})
	}
	addBLAKE2s(16)
	addBLAKE2s(20)
	addBLAKE2s(28)
	addBLAKE2s(32)

	// BLAKE3
	addHash("blake3", "BLAKE3", CategoryBLAKE3, SecuritySecure, 32, []string{"blake3-256"}, func() hash.Hash {
		return blake3.New()
	})

	// Legacy cryptographic hashes
	addHash("md5", "MD5", CategoryLegacy, SecurityLegacy, 16, nil, md5.New)
	addHash("sha1", "SHA-1", CategoryLegacy, SecurityLegacy, 20, nil, sha1.New)
	addHash("ripemd160", "RIPEMD-160", CategoryLegacy, SecurityLegacy, 20, []string{"rmd160"}, ripemd160.New)

	// Non-cryptographic checksums
	addHash("crc32", "CRC-32", CategoryChecksum, SecurityChecksum, 4, []string{"crc32-ieee"}, func() hash.Hash {
		return crc32.NewIEEE()
	})
	addHash("crc32c", "CRC-32C", CategoryChecksum, SecurityChecksum, 4, []string{"crc32-castagnoli"}, func() hash.Hash {
		return crc32.New(crc32.MakeTable(crc32.Castagnoli))
	})
	addHash("adler32", "Adler-32", CategoryChecksum, SecurityChecksum, 4, nil, func() hash.Hash {
		return adler32.New()
	})
	addHash("fnv1a-32", "FNV-1a 32", CategoryChecksum, SecurityChecksum, 4, nil, func() hash.Hash {
		return fnv.New32a()
	})
	addHash("fnv1a-64", "FNV-1a 64", CategoryChecksum, SecurityChecksum, 8, nil, func() hash.Hash {
		return fnv.New64a()
	})
	addHash("xxh32", "xxHash32", CategoryChecksum, SecurityChecksum, 4, []string{"xxhash32"}, xxhash.NewHash32)
	addHash("xxh64", "xxHash64", CategoryChecksum, SecurityChecksum, 8, []string{"xxhash64"}, xxhash.NewHash64)
	addHash("xxh3-64", "XXH3-64", CategoryChecksum, SecurityChecksum, 8, []string{"xxh3"}, func() hash.Hash {
		return xxh3.New()
	})
	addHash("xxh3-128", "XXH3-128", CategoryChecksum, SecurityChecksum, 16, []string{"xxh128"}, func() hash.Hash {
		return xxh3.New128()
	})

	return specs
}

func fromHash(newHash func() hash.Hash) func() (Hasher, error) {
	return func() (Hasher, error) {
		return &hashAdapter{h: newHash()}, nil
	}
}

func fromSHAKE(newShake func() sha3.ShakeHash, size int) func() (Hasher, error) {
	return func() (Hasher, error) {
		return &shakeHasher{h: newShake(), size: size}, nil
	}
}

type shakeHasher struct {
	h    sha3.ShakeHash
	size int
}

func (s *shakeHasher) Write(p []byte) (int, error) { return s.h.Write(p) }

func (s *shakeHasher) Sum() []byte {
	clone := s.h.Clone()
	out := make([]byte, s.size)
	// ShakeHash.Read returns io.EOF only when an output limit is reached;
	// SHAKE has no such limit, so a short read is unexpected.
	_, _ = ioReadFull(clone, out)
	return out
}

func (s *shakeHasher) Size() int { return s.size }
