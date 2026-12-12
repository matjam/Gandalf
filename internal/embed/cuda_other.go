//go:build !linux || !cgo || (!ORT && !ALL)

package embed

func prepareCUDAProvider() {}
