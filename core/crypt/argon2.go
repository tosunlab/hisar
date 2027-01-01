package crypt

import (
	"encoding/binary"
	"errors"
	"hash"
	"sync"

	"golang.org/x/crypto/blake2b"
)

// Argon2 (RFC 9106) in every variant and version, with the secret and associated data that golang.org/x/crypto/argon2
// leaves out. Hisar's own keys use argon2.IDKey (kdf.go); this one opens other apps' files, such as KeePass databases,
// whose default is Argon2d. It follows the generic code of golang.org/x/crypto/argon2 (BSD-3-Clause).

// Argon2Variant is the y of RFC 9106.
type Argon2Variant uint32

const (
	Argon2d  Argon2Variant = 0
	Argon2i  Argon2Variant = 1
	Argon2id Argon2Variant = 2
)

// Argon2 versions: 0x13 is RFC 9106; 0x10 is the older one that overwrites blocks in later passes.
const (
	Argon2Version10 uint32 = 0x10
	Argon2Version13 uint32 = 0x13
)

// Argon2Input is one derivation. MemoryKiB is rounded down to a multiple of 4*Threads, as the reference does.
type Argon2Input struct {
	Variant        Argon2Variant
	Version        uint32
	Password       []byte
	Salt           []byte
	Secret         []byte
	AssociatedData []byte
	Time           uint32
	MemoryKiB      uint32
	Threads        uint32
	KeyLength      uint32
}

var ErrArgon2Input = errors.New("crypt: argon2 parameters are not valid")

const (
	argon2BlockLength = 128
	argon2SyncPoints  = 4
)

type argon2Block [argon2BlockLength]uint64

// DeriveArgon2 returns the tag for input.
func DeriveArgon2(input Argon2Input) ([]byte, error) {
	if input.Variant > Argon2id || (input.Version != Argon2Version10 && input.Version != Argon2Version13) ||
		input.Time < 1 || input.Threads < 1 || input.Threads > 1<<24-1 || input.KeyLength < 4 ||
		uint64(input.MemoryKiB) < 8*uint64(input.Threads) {
		return nil, ErrArgon2Input
	}
	h0 := initArgon2Hash(input)
	memory := input.MemoryKiB / (argon2SyncPoints * input.Threads) * (argon2SyncPoints * input.Threads)
	blocks := initArgon2Blocks(&h0, memory, input.Threads)
	processArgon2Blocks(blocks, input, memory)
	return extractArgon2Key(blocks, memory, input.Threads, input.KeyLength), nil
}

func initArgon2Hash(input Argon2Input) [blake2b.Size + 8]byte {
	var h0 [blake2b.Size + 8]byte
	var params [24]byte
	var length [4]byte
	b2, _ := blake2b.New512(nil)
	binary.LittleEndian.PutUint32(params[0:4], input.Threads)
	binary.LittleEndian.PutUint32(params[4:8], input.KeyLength)
	binary.LittleEndian.PutUint32(params[8:12], input.MemoryKiB)
	binary.LittleEndian.PutUint32(params[12:16], input.Time)
	binary.LittleEndian.PutUint32(params[16:20], input.Version)
	binary.LittleEndian.PutUint32(params[20:24], uint32(input.Variant))
	b2.Write(params[:])
	for _, value := range [][]byte{input.Password, input.Salt, input.Secret, input.AssociatedData} {
		binary.LittleEndian.PutUint32(length[:], uint32(len(value)))
		b2.Write(length[:])
		b2.Write(value)
	}
	b2.Sum(h0[:0])
	return h0
}

func initArgon2Blocks(h0 *[blake2b.Size + 8]byte, memory, threads uint32) []argon2Block {
	var block0 [1024]byte
	blocks := make([]argon2Block, memory)
	for lane := uint32(0); lane < threads; lane++ {
		first := lane * (memory / threads)
		binary.LittleEndian.PutUint32(h0[blake2b.Size+4:], lane)
		for index := uint32(0); index < 2; index++ {
			binary.LittleEndian.PutUint32(h0[blake2b.Size:], index)
			hashArgon2(block0[:], h0[:])
			for word := range blocks[first+index] {
				blocks[first+index][word] = binary.LittleEndian.Uint64(block0[word*8:])
			}
		}
	}
	clear(block0[:])
	return blocks
}

func processArgon2Blocks(blocks []argon2Block, input Argon2Input, memory uint32) {
	threads := input.Threads
	lanes := memory / threads
	segments := lanes / argon2SyncPoints
	variant := input.Variant
	processSegment := func(pass, slice, lane uint32, group *sync.WaitGroup) {
		defer group.Done()
		var addresses, in, zero argon2Block
		isDataIndependent := variant == Argon2i || (variant == Argon2id && pass == 0 && slice < argon2SyncPoints/2)
		if isDataIndependent {
			in[0], in[1], in[2] = uint64(pass), uint64(lane), uint64(slice)
			in[3], in[4], in[5] = uint64(memory), uint64(input.Time), uint64(variant)
		}
		index := uint32(0)
		if pass == 0 && slice == 0 {
			index = 2
			if isDataIndependent {
				in[6]++
				processArgon2Block(&addresses, &in, &zero, false)
				processArgon2Block(&addresses, &addresses, &zero, false)
			}
		}
		offset := lane*lanes + slice*segments + index
		for index < segments {
			previous := offset - 1
			if index == 0 && slice == 0 {
				previous += lanes
			}
			var random uint64
			if isDataIndependent {
				if index%argon2BlockLength == 0 {
					in[6]++
					processArgon2Block(&addresses, &in, &zero, false)
					processArgon2Block(&addresses, &addresses, &zero, false)
				}
				random = addresses[index%argon2BlockLength]
			} else {
				random = blocks[previous][0]
			}
			reference := indexArgon2Alpha(random, lanes, segments, threads, pass, slice, lane, index)
			// Version 0x13 XORs the new block into the one of the previous pass; 0x10 overwrites it.
			processArgon2Block(&blocks[offset], &blocks[previous], &blocks[reference], input.Version == Argon2Version13 && pass > 0)
			index, offset = index+1, offset+1
		}
	}
	for pass := uint32(0); pass < input.Time; pass++ {
		for slice := uint32(0); slice < argon2SyncPoints; slice++ {
			var group sync.WaitGroup
			for lane := uint32(0); lane < threads; lane++ {
				group.Add(1)
				go processSegment(pass, slice, lane, &group)
			}
			group.Wait()
		}
	}
}

func extractArgon2Key(blocks []argon2Block, memory, threads, keyLength uint32) []byte {
	lanes := memory / threads
	for lane := uint32(0); lane < threads-1; lane++ {
		for word, value := range blocks[lane*lanes+lanes-1] {
			blocks[memory-1][word] ^= value
		}
	}
	var last [1024]byte
	for word, value := range blocks[memory-1] {
		binary.LittleEndian.PutUint64(last[word*8:], value)
	}
	key := make([]byte, keyLength)
	hashArgon2(key, last[:])
	clear(last[:])
	for index := range blocks {
		clear(blocks[index][:])
	}
	return key
}

func indexArgon2Alpha(random uint64, lanes, segments, threads, pass, slice, lane, index uint32) uint32 {
	referenceLane := uint32(random>>32) % threads
	if pass == 0 && slice == 0 {
		referenceLane = lane
	}
	area, start := 3*segments, ((slice+1)%argon2SyncPoints)*segments
	if lane == referenceLane {
		area += index
	}
	if pass == 0 {
		area, start = slice*segments, 0
		if slice == 0 || lane == referenceLane {
			area += index
		}
	}
	if index == 0 || lane == referenceLane {
		area--
	}
	position := random & 0xFFFFFFFF
	position = (position * position) >> 32
	position = (position * uint64(area)) >> 32
	return referenceLane*lanes + uint32((uint64(start)+uint64(area)-(position+1))%uint64(lanes))
}

// hashArgon2 is H' of RFC 9106, the variable-length BLAKE2b.
func hashArgon2(out, in []byte) {
	var b2 hash.Hash
	if length := len(out); length < blake2b.Size {
		b2, _ = blake2b.New(length, nil)
	} else {
		b2, _ = blake2b.New512(nil)
	}
	var buffer [blake2b.Size]byte
	binary.LittleEndian.PutUint32(buffer[:4], uint32(len(out)))
	b2.Write(buffer[:4])
	b2.Write(in)
	if len(out) <= blake2b.Size {
		b2.Sum(out[:0])
		return
	}
	outLength := len(out)
	b2.Sum(buffer[:0])
	b2.Reset()
	copy(out, buffer[:32])
	out = out[32:]
	for len(out) > blake2b.Size {
		b2.Write(buffer[:])
		b2.Sum(buffer[:0])
		copy(out, buffer[:32])
		out = out[32:]
		b2.Reset()
	}
	if outLength%blake2b.Size > 0 {
		rounds := ((outLength + 31) / 32) - 2
		b2, _ = blake2b.New(outLength-32*rounds, nil)
	}
	b2.Write(buffer[:])
	b2.Sum(out[:0])
}

func processArgon2Block(out, in1, in2 *argon2Block, isXOR bool) {
	var t argon2Block
	for index := range t {
		t[index] = in1[index] ^ in2[index]
	}
	for index := 0; index < argon2BlockLength; index += 16 {
		blamka(&t[index+0], &t[index+1], &t[index+2], &t[index+3], &t[index+4], &t[index+5], &t[index+6], &t[index+7],
			&t[index+8], &t[index+9], &t[index+10], &t[index+11], &t[index+12], &t[index+13], &t[index+14], &t[index+15])
	}
	for index := 0; index < argon2BlockLength/8; index += 2 {
		blamka(&t[index], &t[index+1], &t[16+index], &t[16+index+1], &t[32+index], &t[32+index+1], &t[48+index], &t[48+index+1],
			&t[64+index], &t[64+index+1], &t[80+index], &t[80+index+1], &t[96+index], &t[96+index+1], &t[112+index], &t[112+index+1])
	}
	if isXOR {
		for index := range t {
			out[index] ^= in1[index] ^ in2[index] ^ t[index]
		}
		return
	}
	for index := range t {
		out[index] = in1[index] ^ in2[index] ^ t[index]
	}
}

func blamkaG(a, b, c, d uint64) (uint64, uint64, uint64, uint64) {
	a += b + 2*uint64(uint32(a))*uint64(uint32(b))
	d ^= a
	d = d>>32 | d<<32
	c += d + 2*uint64(uint32(c))*uint64(uint32(d))
	b ^= c
	b = b>>24 | b<<40
	a += b + 2*uint64(uint32(a))*uint64(uint32(b))
	d ^= a
	d = d>>16 | d<<48
	c += d + 2*uint64(uint32(c))*uint64(uint32(d))
	b ^= c
	b = b>>63 | b<<1
	return a, b, c, d
}

func blamka(t00, t01, t02, t03, t04, t05, t06, t07, t08, t09, t10, t11, t12, t13, t14, t15 *uint64) {
	v00, v01, v02, v03 := *t00, *t01, *t02, *t03
	v04, v05, v06, v07 := *t04, *t05, *t06, *t07
	v08, v09, v10, v11 := *t08, *t09, *t10, *t11
	v12, v13, v14, v15 := *t12, *t13, *t14, *t15
	v00, v04, v08, v12 = blamkaG(v00, v04, v08, v12)
	v01, v05, v09, v13 = blamkaG(v01, v05, v09, v13)
	v02, v06, v10, v14 = blamkaG(v02, v06, v10, v14)
	v03, v07, v11, v15 = blamkaG(v03, v07, v11, v15)
	v00, v05, v10, v15 = blamkaG(v00, v05, v10, v15)
	v01, v06, v11, v12 = blamkaG(v01, v06, v11, v12)
	v02, v07, v08, v13 = blamkaG(v02, v07, v08, v13)
	v03, v04, v09, v14 = blamkaG(v03, v04, v09, v14)
	*t00, *t01, *t02, *t03 = v00, v01, v02, v03
	*t04, *t05, *t06, *t07 = v04, v05, v06, v07
	*t08, *t09, *t10, *t11 = v08, v09, v10, v11
	*t12, *t13, *t14, *t15 = v12, v13, v14, v15
}
