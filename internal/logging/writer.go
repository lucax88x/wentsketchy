package logging

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

type rotatingWriter struct {
	path    string
	limit   int64
	backups int
	report  func(error)
	once    sync.Once
}

func errorRecord(message string, err error) slog.Record {
	record := slog.NewRecord(time.Now(), slog.LevelWarn, message, 0)
	record.Add("component", "logging", "error", err)
	return record
}

func (writer *rotatingWriter) Write(data []byte) (int, error) {
	n, err := writer.append(data)
	if err != nil {
		writer.once.Do(func() {
			if writer.report != nil {
				writer.report(err)
			}
		})
	}
	return n, err
}

func (writer *rotatingWriter) append(data []byte) (int, error) {
	if writer.path == "" {
		return 0, errors.New("log path unavailable")
	}
	if err := os.MkdirAll(filepath.Dir(writer.path), 0700); err != nil {
		return 0, err
	}
	// This lock file is never rotated or unlinked. Open the data file only after
	// acquiring its lock; another callback may have just rotated the old inode.
	lock, err := os.OpenFile(writer.path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return 0, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return 0, err
	}
	defer func() { _ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN) }()
	if err := writer.rotate(int64(len(data))); err != nil {
		return 0, err
	}
	file, err := os.OpenFile(writer.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return 0, err
	}
	n, writeErr := file.Write(data)
	return n, errors.Join(writeErr, file.Close())
}

func (writer *rotatingWriter) rotate(incoming int64) error {
	info, err := os.Stat(writer.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || info.Size() == 0 || info.Size()+incoming <= writer.limit {
		return err
	}
	for index := writer.backups; index > 0; index-- {
		from := writer.path
		if index > 1 {
			from += "." + strconv.Itoa(index-1)
		}
		if err := os.Rename(from, writer.path+"."+strconv.Itoa(index)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("rotate logs: %w", err)
		}
	}
	return nil
}

// Capture retains a bounded prefix while continuing to drain a child's output.
// Read String only after the child has been reaped.
type Capture struct {
	data  []byte
	total int
}

const captureLimit = 4096

// Excerpt bounds diagnostic payloads without changing parser input.
func Excerpt(value string) string {
	if len(value) > captureLimit {
		return value[:captureLimit] + " [truncated]"
	}
	return value
}

func (capture *Capture) Write(data []byte) (int, error) {
	capture.total += len(data)
	capture.data = append(capture.data, data[:min(len(data), captureLimit-len(capture.data))]...)
	return len(data), nil
}

func (capture *Capture) String() string {
	if capture.total > len(capture.data) {
		return string(capture.data) + " [truncated]"
	}
	return string(capture.data)
}
