package backend

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"sucuri/worker/internal/protocol"
)

type TransferItem struct {
	Src      string
	DestName string
}

type TransferJob struct {
	mu         sync.Mutex
	id         int64
	kind       string
	destDir    string
	items      []TransferItem
	policy     string
	applyAll   bool
	paused     bool
	cancelled  bool
	conflictID string
	resolveCh  chan string
	cancelCh   chan struct{}
	cancelOnce sync.Once
	cancelFn   context.CancelFunc
}

type TransferState struct {
	s      *Server
	mu     sync.Mutex
	nextID int64
	jobs   map[int64]*TransferJob
}

func newTransferState(s *Server) *TransferState {
	return &TransferState{s: s, jobs: make(map[int64]*TransferJob)}
}

func (ts *TransferState) close() {
	ts.mu.Lock()
	for _, j := range ts.jobs {
		j.cancel()
	}
	ts.mu.Unlock()
}

func (j *TransferJob) cancel() {
	j.mu.Lock()
	j.cancelled = true
	if j.cancelFn != nil {
		j.cancelFn()
	}
	j.mu.Unlock()
	j.cancelOnce.Do(func() { close(j.cancelCh) })
}

func (j *TransferJob) isCancelled() bool {
	select {
	case <-j.cancelCh:
		return true
	default:
		return false
	}
}

func (j *TransferJob) waitWhilePaused() bool {
	for {
		if j.isCancelled() {
			return false
		}
		j.mu.Lock()
		paused := j.paused
		j.mu.Unlock()
		if !paused {
			return true
		}
		select {
		case <-j.cancelCh:
			return false
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func (j *TransferJob) currentPolicy() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.policy == "" {
		return "ask"
	}
	return j.policy
}

func (j *TransferJob) setPolicyIfApplyAll(policy string) {
	j.mu.Lock()
	if j.applyAll {
		j.policy = policy
	}
	j.mu.Unlock()
}

func (j *TransferJob) solveConflict(ctx context.Context, conflictID string) (string, bool) {
	ch := make(chan string, 1)
	j.mu.Lock()
	j.conflictID = conflictID
	j.resolveCh = ch
	j.mu.Unlock()
	select {
	case <-j.cancelCh:
		return "", false
	case <-ctx.Done():
		return "", false
	case choice := <-ch:
		return choice, true
	}
}

func (j *TransferJob) resolve(conflictID, choice string, applyAll bool) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.resolveCh == nil {
		return false
	}
	if conflictID != "" && j.conflictID != "" && conflictID != j.conflictID {
		return false
	}
	if applyAll {
		j.applyAll = true
		switch choice {
		case "overwrite", "merge":
			j.policy = "overwrite"
		case "keep_both":
			j.policy = "keep_both"
		case "skip":
			j.policy = "skip"
		}
	}
	select {
	case j.resolveCh <- choice:
		j.resolveCh = nil
		j.conflictID = ""
		return true
	default:
		return false
	}
}

func uniqueCopyPath(path string) string {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return path
	}
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; i < 10000; i++ {
		var cand string
		if i == 1 {
			cand = filepath.Join(dir, stem+" (copy)"+ext)
		} else {
			cand = filepath.Join(dir, fmt.Sprintf("%s (copy %d)%s", stem, i, ext))
		}
		if _, err := os.Lstat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s (copy %d)%s", stem, time.Now().UnixNano(), ext))
}

func copyFileProgress(ctx context.Context, job *TransferJob, src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
	if err != nil {
		return err
	}
	buf := make([]byte, 128*1024)
	for {
		if !job.waitWhilePaused() {
			_ = out.Close()
			return context.Canceled
		}
		select {
		case <-ctx.Done():
			_ = out.Close()
			return ctx.Err()
		default:
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				_ = out.Close()
				return werr
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = out.Close()
			return rerr
		}
	}
	if err := out.Close(); err != nil {
		return err
	}
	if fi, err := os.Stat(src); err == nil {
		_ = os.Chtimes(dst, time.Now(), fi.ModTime())
	}
	return nil
}

func copyTreeTransfer(ctx context.Context, job *TransferJob, src, dst string, overwrite bool) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		_ = os.Remove(dst)
		return os.Symlink(target, dst)
	}
	if fi.IsDir() {
		if overwrite {
			if existing, err := os.Lstat(dst); err == nil && existing.IsDir() {
				// Merge directory contents.
			}
		}
		if err := os.MkdirAll(dst, fi.Mode().Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, de := range entries {
			if !job.waitWhilePaused() {
				return context.Canceled
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
			if err := copyTreeTransfer(ctx, job, filepath.Join(src, de.Name()), filepath.Join(dst, de.Name()), overwrite); err != nil {
				return err
			}
		}
		return nil
	}
	return copyFileProgress(ctx, job, src, dst, fi.Mode())
}

func (ts *TransferState) start(p Params) (map[string]any, error) {
	ts.mu.Lock()
	ts.nextID++
	id := ts.nextID
	ts.mu.Unlock()

	kind := p.Str("kind")
	if kind == "" {
		kind = "copy"
	}
	destDir := p.FirstStr("dest_dir", "destDir")
	var items []TransferItem
	for _, v := range p.Array("items") {
		m, ok := asMap(v)
		if !ok {
			continue
		}
		src, _ := asString(m["src"])
		if src == "" {
			src, _ = asString(m["path"])
		}
		if src == "" {
			continue
		}
		destName, _ := asString(m["destName"])
		if destName == "" {
			destName, _ = asString(m["dest_name"])
		}
		if destName == "" {
			destName = filepath.Base(src)
		}
		items = append(items, TransferItem{Src: src, DestName: destName})
	}
	// Also accept canonical srcs list.
	for _, src := range p.Strings("srcs") {
		if src != "" {
			items = append(items, TransferItem{Src: src, DestName: filepath.Base(src)})
		}
	}
	policy := p.FirstStr("conflict_policy", "conflictPolicy")
	ctx, cancel := context.WithCancel(ts.s.ctx)
	job := &TransferJob{
		id: id, kind: kind, destDir: destDir, items: items, policy: policy,
		cancelCh: make(chan struct{}), cancelFn: cancel,
	}
	ts.s.registerJob(fmt.Sprintf("%d", id), cancel)
	ts.mu.Lock()
	ts.jobs[id] = job
	ts.mu.Unlock()

	if len(items) > 0 {
		go ts.run(ctx, job)
	} else {
		go func() {
			ts.s.emit("transfer.done", id, nil, map[string]any{
				"job_id": id, "jobId": id, "failures": []any{},
				"destDir": destDir, "dest_dir": destDir, "sources": []string{},
			})
			ts.cleanup(id)
		}()
	}
	return map[string]any{"job_id": id}, nil
}

func (ts *TransferState) cleanup(id int64) {
	ts.mu.Lock()
	delete(ts.jobs, id)
	ts.mu.Unlock()
	ts.s.unregisterJob(fmt.Sprintf("%d", id))
}

func (ts *TransferState) get(id int64) *TransferJob {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.jobs[id]
}

func (ts *TransferState) run(ctx context.Context, job *TransferJob) {
	defer ts.cleanup(job.id)
	total := len(job.items)
	done := 0
	var failures []string
	emitProgress := func(state string) {
		if len(job.items) == 0 {
			return
		}
		idx := done
		if idx >= len(job.items) {
			idx = len(job.items) - 1
		}
		item := job.items[idx]
		frac := 0.0
		if total > 0 {
			frac = float64(done) / float64(total)
		}
		ts.s.emit("transfer.progress", job.id, nil, map[string]any{
			"job_id": job.id, "jobId": job.id, "label": filepath.Base(item.Src),
			"kind": job.kind, "destDir": job.destDir, "dest_dir": job.destDir,
			"total": total, "done": done, "frac": frac, "state": state,
			"src": item.Src, "bytes": done, "bytes_done": done,
		})
	}
	emitProgress("running")
	for i, item := range job.items {
		if !job.waitWhilePaused() || job.isCancelled() {
			ts.emitCancelled(job, failures)
			return
		}
		select {
		case <-ctx.Done():
			ts.emitCancelled(job, failures)
			return
		default:
		}
		dst := filepath.Join(job.destDir, item.DestName)
		policy := job.currentPolicy()
		destExists := false
		if _, err := os.Lstat(dst); err == nil {
			destExists = true
		}
		if destExists {
			effective := policy
			if effective == "" || effective == "ask" {
				conflictID := fmt.Sprintf("%d-%d", job.id, i)
				ts.s.emit("transfer.conflict", job.id, nil, map[string]any{
					"job_id": job.id, "jobId": job.id, "src": item.Src,
					"destName": filepath.Base(dst), "dest_name": filepath.Base(dst),
					"destDir": job.destDir, "dest_dir": job.destDir,
					"isDir": isDirPath(item.Src), "conflict_id": conflictID,
				})
				choice, ok := job.solveConflict(ctx, conflictID)
				if !ok {
					ts.emitCancelled(job, failures)
					return
				}
				switch choice {
				case "overwrite", "merge":
					effective = "overwrite"
					if job.applyAll {
						job.setPolicyIfApplyAll("overwrite")
					}
				case "keep_both":
					effective = "keep_both"
					if job.applyAll {
						job.setPolicyIfApplyAll("keep_both")
					}
				case "cancelled", "cancel":
					job.cancel()
					ts.emitCancelled(job, failures)
					return
				default:
					effective = "skip"
					if job.applyAll {
						job.setPolicyIfApplyAll("skip")
					}
				}
			}
			switch effective {
			case "skip":
				done++
				emitProgress("running")
				continue
			case "keep_both":
				dst = uniqueCopyPath(dst)
			case "overwrite":
				if isDirPath(dst) && !isDirPath(item.Src) {
					_ = removeRecursive(dst)
				}
			}
		}
		var err error
		if job.kind == "move" {
			err = moveWithProgress(ctx, job, item.Src, dst)
		} else {
			err = copyTreeTransfer(ctx, job, item.Src, dst, true)
		}
		if job.isCancelled() || err == context.Canceled {
			ts.emitCancelled(job, failures)
			return
		}
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", item.Src, err))
		}
		done++
		emitProgress("running")
	}
	if job.isCancelled() {
		ts.emitCancelled(job, failures)
		return
	}
	if failures == nil {
		failures = []string{}
	}
	ts.s.emit("transfer.done", job.id, nil, map[string]any{
		"job_id": job.id, "jobId": job.id, "failures": failures,
		"destDir": job.destDir, "dest_dir": job.destDir, "sources": job.sourcePaths(),
	})
}

func (ts *TransferState) emitCancelled(job *TransferJob, failures []string) {
	if failures == nil {
		failures = []string{}
	}
	ts.s.emit("transfer.cancelled", job.id, nil, map[string]any{
		"job_id": job.id, "jobId": job.id, "failures": failures,
		"destDir": job.destDir, "dest_dir": job.destDir, "sources": job.sourcePaths(),
	})
}

func (j *TransferJob) sourcePaths() []string {
	out := make([]string, 0, len(j.items))
	for _, it := range j.items {
		if it.Src != "" {
			out = append(out, it.Src)
		}
	}
	return out
}

func isDirPath(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.IsDir()
}

func moveWithProgress(ctx context.Context, job *TransferJob, src, dst string) error {
	if job.isCancelled() {
		return context.Canceled
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if _, err := os.Lstat(dst); os.IsNotExist(err) {
		if err := os.Rename(src, dst); err == nil {
			return nil
		}
	}
	if err := copyTreeTransfer(ctx, job, src, dst, true); err != nil {
		return err
	}
	return removeRecursive(src)
}

func (ts *TransferState) dispatch(method string, p Params) (any, error) {
	switch method {
	case "transfer.start":
		return ts.start(p)
	case "transfer.pause", "transfer.resume", "transfer.cancel":
		id := p.FirstInt(0, "job_id", "jobId")
		if id == 0 {
			return nil, invalidf("job_id is required")
		}
		job := ts.get(id)
		if job == nil {
			return map[string]any{"accepted": false}, nil
		}
		switch method {
		case "transfer.pause":
			job.mu.Lock()
			job.paused = true
			job.mu.Unlock()
		case "transfer.resume":
			job.mu.Lock()
			job.paused = false
			job.mu.Unlock()
		case "transfer.cancel":
			job.cancel()
		}
		return map[string]any{"accepted": true}, nil
	case "transfer.resolve":
		id := p.FirstInt(0, "job_id", "jobId")
		job := ts.get(id)
		if job == nil {
			return map[string]any{"accepted": false}, nil
		}
		ok := job.resolve(p.Str("conflict_id"), p.FirstStr("choice", "action"), p.Bool("apply_all", false))
		return map[string]any{"accepted": ok}, nil
	default:
		return nil, unsupported(method)
	}
}

func (s *Server) dispatchTransfer(method string, p Params) (any, error) {
	return s.transferSt.dispatch(method, p)
}

var _ = protocol.ErrCancelled
