package splitter

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

type copyJob struct {
	binIdx  int
	src     string
	dstName string
}

func Run(ctx context.Context, plan Plan, progress chan<- Progress) {
	defer close(progress)

	innerCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	for _, b := range plan.Bins {
		path := plan.BinPath(b.Index)
		if _, err := os.Stat(path); err == nil {
			progress <- Progress{Err: fmt.Errorf("target folder already exists: %s", path)}
			return
		} else if !os.IsNotExist(err) {
			progress <- Progress{Err: fmt.Errorf("stat %s: %w", path, err)}
			return
		}
	}

	for _, b := range plan.Bins {
		if err := os.MkdirAll(plan.BinPath(b.Index), 0o755); err != nil {
			progress <- Progress{Err: fmt.Errorf("mkdir %s: %w", plan.BinPath(b.Index), err)}
			return
		}
	}

	jobs := make(chan copyJob, 64)

	go func() {
		defer close(jobs)
		for _, b := range plan.Bins {
			for _, f := range b.Files {
				select {
				case <-innerCtx.Done():
					return
				case jobs <- copyJob{binIdx: b.Index, src: f.AbsPath, dstName: f.DstName}:
				}
			}
		}
	}()

	workers := max(runtime.NumCPU(), 1)

	var (
		wg      sync.WaitGroup
		errOnce sync.Once
	)
	reportErr := func(err error) {
		errOnce.Do(func() {
			cancel()
			select {
			case progress <- Progress{Err: err}:
			default:
			}
		})
	}

	for range workers {
		wg.Go(func() {
			for {
				select {
				case <-innerCtx.Done():
					return
				case job, ok := <-jobs:
					if !ok {
						return
					}
					dst := filepath.Join(plan.BinPath(job.binIdx), job.dstName)
					n, err := copyFile(innerCtx, job.src, dst)
					if err != nil {
						if innerCtx.Err() == nil {
							reportErr(err)
						}
						return
					}
					select {
					case progress <- Progress{BytesCopied: n, FilesDone: 1}:
					case <-innerCtx.Done():
						return
					}
				}
			}
		})
	}
	wg.Wait()
}

func copyFile(ctx context.Context, src, dst string) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, fmt.Errorf("open %s: %w", src, err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return 0, fmt.Errorf("create %s: %w", dst, err)
	}
	buf := make([]byte, 1<<20)
	var total int64
	for {
		select {
		case <-ctx.Done():
			out.Close()
			os.Remove(dst)
			return total, ctx.Err()
		default:
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				out.Close()
				os.Remove(dst)
				return total, fmt.Errorf("write %s: %w", dst, werr)
			}
			total += int64(n)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			os.Remove(dst)
			return total, fmt.Errorf("read %s: %w", src, rerr)
		}
	}
	if err := out.Close(); err != nil {
		return total, fmt.Errorf("close %s: %w", dst, err)
	}
	return total, nil
}
