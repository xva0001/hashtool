package hashes

import (
	"bytes"
	"context"
	"encoding/hex"
	"io"
	"strings"
	"testing"
)

// Known-answer vectors for the ASCII bytes "abc".
var abcVectors = map[string]string{
	"sha224":       "23097d223405d8228642a477bda255b32aadbce4bda0b3f7e36c9da7",
	"sha256":       "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
	"sha384":       "cb00753f45a35e8bb5a03d699ac65007272c32ab0eded1631a8b605a43ff5bed8086072ba1e7cc2358baeca134c825a7",
	"sha512":       "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f",
	"sha512-224":   "4634270f707b6a54daae7530460842e20e37ed265ceee9a43e8924aa",
	"sha512-256":   "53048e2681941ef99b2e29b76b4c7dabe4c2d0c634fc6d46e0e2f13107e7af23",
	"sha3-224":     "e642824c3f8cf24ad09234ee7d3c766fc9a3a5168d0c94ad73b46fdf",
	"sha3-256":     "3a985da74fe225b2045c172d6bd390bd855f086e3e9d525b46bfe24511431532",
	"sha3-384":     "ec01498288516fc926459f58e2c6ad8df9b473cb0fc08c2596da7cf0e49be4b298d88cea927ac7f539f1edf228376d25",
	"sha3-512":     "b751850b1a57168a5693cd924b6b096e08f621827444f70d884f5d0240d2712e10e116e9192af3c91a7ec57647e3934057340b4cf408d5a56592f8274eec53f0",
	"shake128-128": "5881092dd818bf5cf8a3ddb793fbcba7",
	"shake128-256": "5881092dd818bf5cf8a3ddb793fbcba74097d5c526a6d35f97b83351940f2cc8",
	"shake256-256": "483366601360a8771c6863080cc4114d8db44530f8f1e1ee4f94ea37e78b5739",
	"shake256-512": "483366601360a8771c6863080cc4114d8db44530f8f1e1ee4f94ea37e78b5739d5a15bef186a5386c75744c0527e1faa9f8726e462a12a4feb06bd8801e751e4",
	"blake2b-256":  "bddd813c634239723171ef3fee98579b94964e3bb1cb3e427262c8c068d52319",
	"blake2b-384":  "6f56a82c8e7ef526dfe182eb5212f7db9df1317e57815dbda46083fc30f54ee6c66ba83be64b302d7cba6ce15bb556f4",
	"blake2b-512":  "ba80a53f981c4d0d6a2797b69f12f6e94c212f14685ac4b74b12bb6fdbffa2d17d87c5392aab792dc252d5de4533cc9518d38aa8dbf1925ab92386edd4009923",
	"blake2s-128":  "aa4938119b1dc7b87cbad0ffd200d0ae",
	"blake2s-160":  "5ae3b99be29b01834c3b508521ede60438f8de17",
	"blake2s-224":  "0b033fc226df7abde29f67a05d3dc62cf271ef3dfea4d387407fbd55",
	"blake2s-256":  "508c5e8c327c14e2e1a72ba34eeb452f37458b209ed63a294d999b4c86675982",
	"blake3":       "6437b3ac38465133ffb63b75273a8db548c558465d79db03fd359c6cd5bd9d85",
	"md5":          "900150983cd24fb0d6963f7d28e17f72",
	"sha1":         "a9993e364706816aba3e25717850c26c9cd0d89d",
	"ripemd160":    "8eb208f7e05d987a9b044a8e98c6b087f15a0bfc",
	"crc32":        "352441c2",
	"crc32c":       "364b3fb7",
	"adler32":      "024d0127",
	"fnv1a-32":     "1a47e90b",
	"fnv1a-64":     "e71fa2190541574b",
	"xxh32":        "32d153ff",
	"xxh64":        "44bc2cf5ad770999",
	"xxh3-64":      "78af5f94892f3950",
	"xxh3-128":     "06b05ab6733a618578af5f94892f3950",
}

func TestKnownAnswerVectors(t *testing.T) {
	all := All()
	if len(all) != 34 {
		t.Fatalf("All() returned %d algorithms, want 34", len(all))
	}
	if len(abcVectors) != len(all) {
		t.Fatalf("test has %d vectors for %d algorithms", len(abcVectors), len(all))
	}

	for _, spec := range all {
		spec := spec
		t.Run(spec.ID, func(t *testing.T) {
			want, ok := abcVectors[spec.ID]
			if !ok {
				t.Fatalf("missing known-answer vector for %s", spec.ID)
			}
			got, n, err := HashBytes(context.Background(), []byte("abc"), []Spec{spec}, nil)
			if err != nil {
				t.Fatalf("HashBytes: %v", err)
			}
			if n != 3 {
				t.Fatalf("bytes read = %d, want 3", n)
			}
			if gotHex := got[0].Hex(); gotHex != want {
				t.Fatalf("digest = %s, want %s", gotHex, want)
			}
			if got[0].Spec.Size != spec.Size {
				t.Fatalf("spec size = %d, want %d", got[0].Spec.Size, spec.Size)
			}
		})
	}
}

func TestSelect(t *testing.T) {
	all, err := Select(nil)
	if err != nil || len(all) != 34 {
		t.Fatalf("Select(nil) = %d specs, err %v; want 34", len(all), err)
	}

	all, err = Select([]string{"all"})
	if err != nil || len(all) != 34 {
		t.Fatalf("Select(all) = %d specs, err %v; want 34", len(all), err)
	}

	selected, err := Select([]string{"SHA256", "sha2-256", "sha-256", "BLAKE3"})
	if err != nil {
		t.Fatalf("Select aliases: %v", err)
	}
	if got, want := len(selected), 2; got != want {
		t.Fatalf("Select aliases returned %d specs, want %d", got, want)
	}
	if selected[0].ID != "sha256" || selected[1].ID != "blake3" {
		t.Fatalf("Select aliases returned %q, %q", selected[0].ID, selected[1].ID)
	}

	for _, name := range []string{"shake128-256", "SHAKE_256_512", "blake2b512", "xxh3-64", "crc32c"} {
		if _, ok := Lookup(name); !ok {
			t.Fatalf("Lookup(%q) failed", name)
		}
	}

	if _, err := Select([]string{"sha256", "definitely-not-a-hash"}); err == nil {
		t.Fatal("Select accepted an unknown hash")
	}
	if _, err := Select([]string{""}); err == nil {
		t.Fatal("Select accepted an empty hash name")
	}
}

func TestStreamingAndSumStability(t *testing.T) {
	data := bytes.Repeat([]byte("0123456789abcdef"), 1024)
	selected := All()

	whole, _, err := HashBytes(context.Background(), data, selected, nil)
	if err != nil {
		t.Fatalf("HashBytes: %v", err)
	}

	for _, spec := range selected {
		spec := spec
		t.Run(spec.ID, func(t *testing.T) {
			h, err := spec.new()
			if err != nil {
				t.Fatalf("new hasher: %v", err)
			}
			for i := 0; i < len(data); i += 37 {
				end := i + 37
				if end > len(data) {
					end = len(data)
				}
				if _, err := h.Write(data[i:end]); err != nil {
					t.Fatalf("Write: %v", err)
				}
			}
			first := h.Sum()
			second := h.Sum()
			if !bytes.Equal(first, second) {
				t.Fatal("Sum is not stable")
			}
			found := false
			for _, digest := range whole {
				if digest.Spec.ID == spec.ID {
					found = true
					if !bytes.Equal(first, digest.Sum) {
						t.Fatalf("streamed digest %s != combined digest %s", hex.EncodeToString(first), digest.Hex())
					}
				}
			}
			if !found {
				t.Fatalf("missing combined digest for %s", spec.ID)
			}
		})
	}
}

func TestComputeReaderCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := ComputeReader(ctx, bytes.NewReader([]byte("abc")), All(), nil)
	if err == nil {
		t.Fatal("ComputeReader succeeded with a cancelled context")
	}
}

type chunks struct {
	data []byte
	n    int
}

func (r *chunks) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	if len(p) > r.n {
		p = p[:r.n]
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func TestComputeReaderArbitraryReadSizes(t *testing.T) {
	data := bytes.Repeat([]byte("small reads"), 300)
	whole, _, err := HashBytes(context.Background(), data, All(), nil)
	if err != nil {
		t.Fatalf("HashBytes: %v", err)
	}
	parts, _, err := ComputeReader(context.Background(), &chunks{data: append([]byte(nil), data...), n: 3}, All(), nil)
	if err != nil {
		t.Fatalf("ComputeReader: %v", err)
	}
	for i := range whole {
		if !bytes.Equal(whole[i].Sum, parts[i].Sum) {
			t.Fatalf("%s differed when read in three-byte chunks", whole[i].Spec.ID)
		}
	}
}

func TestLegacyAndChecksumDeclared(t *testing.T) {
	for _, id := range []string{"md5", "sha1", "ripemd160"} {
		spec, ok := Lookup(id)
		if !ok || spec.Security != SecurityLegacy {
			t.Fatalf("%s is not declared legacy", id)
		}
	}
	for _, id := range []string{"crc32", "crc32c", "adler32", "fnv1a-32", "fnv1a-64", "xxh32", "xxh64", "xxh3-64", "xxh3-128"} {
		spec, ok := Lookup(id)
		if !ok || spec.Security != SecurityChecksum {
			t.Fatalf("%s is not declared non-cryptographic", id)
		}
	}
	if !strings.HasSuffix(string(CategorySHAKE), "shake") {
		t.Fatal("unexpected SHAKE category value")
	}
}
