package index

import (
	"encoding/binary"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	blobMagic      = 0x484E4952
	blobVersion    = 1
	headerSize     = 64
	bucketDescSize = 48
	tableSize      = NumBuckets * bucketDescSize
	dataStart      = headerSize + tableSize
)

func bytesOf[T any](s []T) []byte {
	if len(s) == 0 {
		return nil
	}
	var z T
	sz := int(unsafe.Sizeof(z))
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(s))), len(s)*sz)
}

func sliceOf[T any](b []byte, off, count int) []T {
	if count == 0 {
		return nil
	}
	return unsafe.Slice((*T)(unsafe.Pointer(&b[off])), count)
}

func appendAligned(buf, data []byte, off *uint64) []byte {
	for len(buf)%8 != 0 {
		buf = append(buf, 0)
	}
	*off = uint64(len(buf))
	return append(buf, data...)
}

type bucketDesc struct {
	kind, n, k   uint32
	cOff, csOff  uint64
	pvOff, fOff  uint64
}

func (ix *Index) Write(path string, totalN int) error {
	buf := make([]byte, dataStart)
	var descs [NumBuckets]bucketDesc

	for k := 0; k < NumBuckets; k++ {
		if iv := ix.ivf[k]; iv != nil {
			descs[k].kind = 2
			descs[k].n = uint32(iv.N)
			descs[k].k = uint32(iv.K)
			buf = appendAligned(buf, bytesOf(iv.Centroids), &descs[k].cOff)
			buf = appendAligned(buf, bytesOf(iv.CellStart), &descs[k].csOff)
			buf = appendAligned(buf, bytesOf(iv.PointVec), &descs[k].pvOff)
			buf = appendAligned(buf, bytesOf(iv.Fraud), &descs[k].fOff)
		} else if fl := ix.flat[k]; fl != nil {
			descs[k].kind = 1
			descs[k].n = uint32(fl.N)
			buf = appendAligned(buf, bytesOf(fl.Vecs), &descs[k].pvOff)
			buf = appendAligned(buf, bytesOf(fl.Fraud), &descs[k].fOff)
		}
	}

	binary.LittleEndian.PutUint32(buf[0:], blobMagic)
	binary.LittleEndian.PutUint32(buf[4:], blobVersion)
	binary.LittleEndian.PutUint32(buf[8:], uint32(totalN))
	binary.LittleEndian.PutUint32(buf[12:], Dims)
	binary.LittleEndian.PutUint32(buf[16:], NumBuckets)

	for k := 0; k < NumBuckets; k++ {
		base := headerSize + k*bucketDescSize
		d := descs[k]
		binary.LittleEndian.PutUint32(buf[base:], d.kind)
		binary.LittleEndian.PutUint32(buf[base+4:], d.n)
		binary.LittleEndian.PutUint32(buf[base+8:], d.k)
		binary.LittleEndian.PutUint64(buf[base+16:], d.cOff)
		binary.LittleEndian.PutUint64(buf[base+24:], d.csOff)
		binary.LittleEndian.PutUint64(buf[base+32:], d.pvOff)
		binary.LittleEndian.PutUint64(buf[base+40:], d.fOff)
	}

	return os.WriteFile(path, buf, 0o644)
}

func Open(path string) (*Index, []byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	size := int(fi.Size())
	data, err := syscall.Mmap(int(f.Fd()), 0, size, syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, nil, err
	}
	if binary.LittleEndian.Uint32(data[0:]) != blobMagic {
		return nil, nil, fmt.Errorf("bad magic")
	}

	ix := &Index{}
	for k := 0; k < NumBuckets; k++ {
		base := headerSize + k*bucketDescSize
		kind := binary.LittleEndian.Uint32(data[base:])
		n := int(binary.LittleEndian.Uint32(data[base+4:]))
		K := int(binary.LittleEndian.Uint32(data[base+8:]))
		cOff := int(binary.LittleEndian.Uint64(data[base+16:]))
		csOff := int(binary.LittleEndian.Uint64(data[base+24:]))
		pvOff := int(binary.LittleEndian.Uint64(data[base+32:]))
		fOff := int(binary.LittleEndian.Uint64(data[base+40:]))
		switch kind {
		case 2:
			ix.ivf[k] = &IVF{
				K:         K,
				N:         n,
				Centroids: sliceOf[float32](data, cOff, K*Dims),
				CellStart: sliceOf[int32](data, csOff, K+1),
				PointVec:  sliceOf[int16](data, pvOff, n*Dims),
				Fraud:     sliceOf[bool](data, fOff, n),
			}
		case 1:
			ix.flat[k] = &Bucket{
				N:     n,
				Vecs:  sliceOf[int16](data, pvOff, n*Dims),
				Fraud: sliceOf[bool](data, fOff, n),
			}
		}
	}
	return ix, data, nil
}
