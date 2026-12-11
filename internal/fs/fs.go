package fs

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"godesk/internal/protocol"
)

const ChunkSize = 128 * 1024 // 128 KiB, matching RustDesk BUF_SIZE in libs/base/src/fs.rs

type uploadJob struct {
	id         int32
	targetPath string
	tmpPath    string
	file       *os.File
}

// Manager handles RustDesk-compatible FileAction and FileResponse messages for a session.
type Manager struct {
	mu      sync.Mutex
	uploads map[int32]*uploadJob
	cancels map[int32]bool
}

func NewManager() *Manager {
	return &Manager{
		uploads: make(map[int32]*uploadJob),
		cancels: make(map[int32]bool),
	}
}

func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, job := range m.uploads {
		if job.file != nil {
			_ = job.file.Close()
		}
		_ = os.Remove(job.tmpPath)
		delete(m.uploads, id)
	}
}

// ReadDir lists directory entries (or logical drives for "/" on Windows).
func ReadDir(path string, includeHidden bool) (*protocol.FileDirectory, error) {
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		path = home
	}

	if runtime.GOOS == "windows" && path == "/" {
		return &protocol.FileDirectory{
			Path:    "/",
			Entries: listDrives(),
		}, nil
	}

	// Normalize Windows drive root like "C:" -> "C:\"
	readPath := path
	if runtime.GOOS == "windows" && len(readPath) == 2 && readPath[1] == ':' {
		readPath += `\`
	}

	dirEntries, err := os.ReadDir(readPath)
	if err != nil {
		return nil, err
	}

	out := &protocol.FileDirectory{
		Path: readPath,
	}
	for _, de := range dirEntries {
		name := de.Name()
		fullPath := filepath.Join(readPath, name)
		hidden := isHiddenFile(name, fullPath)
		if hidden && !includeHidden {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		entryType := protocol.FileTypeFile
		var size uint64
		mode := info.Mode()
		if mode&os.ModeSymlink != 0 {
			if target, err := os.Stat(fullPath); err == nil && target.IsDir() {
				entryType = protocol.FileTypeDirLink
			} else {
				entryType = protocol.FileTypeFileLink
			}
		} else if info.IsDir() {
			entryType = protocol.FileTypeDir
		} else {
			size = uint64(info.Size())
		}

		out.Entries = append(out.Entries, &protocol.FileEntry{
			EntryType:    entryType,
			Name:         name,
			IsHidden:     hidden,
			Size:         size,
			ModifiedTime: uint64(info.ModTime().Unix()),
		})
	}
	return out, nil
}

// HandleAction processes an incoming FileAction and emits FileResponse messages via sendFn.
func (m *Manager) HandleAction(act *protocol.FileAction, sendFn func(*protocol.Message) error) {
	if act == nil {
		return
	}

	switch {
	case act.ReadDir != nil:
		dir, err := ReadDir(act.ReadDir.Path, act.ReadDir.IncludeHidden)
		if err != nil {
			_ = sendFn(fileErrMsg(0, 0, err.Error()))
			return
		}
		_ = sendFn(&protocol.Message{FileResponse: &protocol.FileResponse{Dir: dir}})

	case act.Create != nil:
		if err := os.MkdirAll(act.Create.Path, 0o755); err != nil {
			_ = sendFn(fileErrMsg(act.Create.ID, 0, err.Error()))
			return
		}
		_ = sendFn(fileDoneMsg(act.Create.ID, 0))

	case act.RemoveFile != nil:
		if err := os.Remove(act.RemoveFile.Path); err != nil {
			_ = sendFn(fileErrMsg(act.RemoveFile.ID, act.RemoveFile.FileNum, err.Error()))
			return
		}
		_ = sendFn(fileDoneMsg(act.RemoveFile.ID, act.RemoveFile.FileNum))

	case act.RemoveDir != nil:
		var err error
		if act.RemoveDir.Recursive {
			err = os.RemoveAll(act.RemoveDir.Path)
		} else {
			err = os.Remove(act.RemoveDir.Path)
		}
		if err != nil {
			_ = sendFn(fileErrMsg(act.RemoveDir.ID, 0, err.Error()))
			return
		}
		_ = sendFn(fileDoneMsg(act.RemoveDir.ID, 0))

	case act.Rename != nil:
		if err := validateBaseName(act.Rename.NewName); err != nil {
			_ = sendFn(fileErrMsg(act.Rename.ID, 0, err.Error()))
			return
		}
		dst := filepath.Join(filepath.Dir(act.Rename.Path), act.Rename.NewName)
		if err := os.Rename(act.Rename.Path, dst); err != nil {
			_ = sendFn(fileErrMsg(act.Rename.ID, 0, err.Error()))
			return
		}
		_ = sendFn(fileDoneMsg(act.Rename.ID, 0))

	case act.Cancel != nil:
		m.mu.Lock()
		m.cancels[act.Cancel.ID] = true
		if job, ok := m.uploads[act.Cancel.ID]; ok {
			if job.file != nil {
				_ = job.file.Close()
			}
			_ = os.Remove(job.tmpPath)
			delete(m.uploads, act.Cancel.ID)
		}
		m.mu.Unlock()

	case act.Send != nil:
		go m.streamFileToPeer(act.Send, sendFn)

	case act.Receive != nil:
		if err := m.startUpload(act.Receive); err != nil {
			_ = sendFn(fileErrMsg(act.Receive.ID, 0, err.Error()))
			return
		}
		// Confirm ready to receive from offset 0.
		_ = sendFn(&protocol.Message{
			FileAction: &protocol.FileAction{
				SendConfirm: &protocol.FileTransferSendConfirmRequest{
					ID:        act.Receive.ID,
					FileNum:   0,
					OffsetBlk: 0,
				},
			},
		})
	}
}

func (m *Manager) streamFileToPeer(req *protocol.FileTransferSendRequest, sendFn func(*protocol.Message) error) {
	info, err := os.Stat(req.Path)
	if err != nil {
		_ = sendFn(fileErrMsg(req.ID, req.FileNum, err.Error()))
		return
	}
	if info.IsDir() {
		_ = sendFn(fileErrMsg(req.ID, req.FileNum, "directory download not supported in single-file mode"))
		return
	}

	f, err := os.Open(req.Path)
	if err != nil {
		_ = sendFn(fileErrMsg(req.ID, req.FileNum, err.Error()))
		return
	}
	defer f.Close()

	// Send single-file metadata Dir entry matching RustDesk protocol.
	_ = sendFn(&protocol.Message{
		FileResponse: &protocol.FileResponse{
			Dir: &protocol.FileDirectory{
				ID:   req.ID,
				Path: req.Path,
				Entries: []*protocol.FileEntry{{
					EntryType:    protocol.FileTypeFile,
					Name:         filepath.Base(req.Path),
					Size:         uint64(info.Size()),
					ModifiedTime: uint64(info.ModTime().Unix()),
				}},
			},
		},
	})

	buf := make([]byte, ChunkSize)
	var blkID uint32
	for {
		m.mu.Lock()
		cancelled := m.cancels[req.ID]
		m.mu.Unlock()
		if cancelled {
			m.mu.Lock()
			delete(m.cancels, req.ID)
			m.mu.Unlock()
			return
		}

		n, rerr := f.Read(buf)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			err = sendFn(&protocol.Message{
				FileResponse: &protocol.FileResponse{
					Block: &protocol.FileTransferBlock{
						ID:         req.ID,
						FileNum:    req.FileNum,
						Data:       chunk,
						Compressed: false,
						BlkID:      blkID,
					},
				},
			})
			if err != nil {
				return
			}
			blkID++
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = sendFn(fileErrMsg(req.ID, req.FileNum, rerr.Error()))
			return
		}
	}
	_ = sendFn(fileDoneMsg(req.ID, req.FileNum))
}

func (m *Manager) startUpload(req *protocol.FileTransferReceiveRequest) error {
	if req.Path == "" {
		return errors.New("empty destination path")
	}
	target := req.Path
	if len(req.Files) > 0 && req.Files[0] != nil && req.Files[0].Name != "" {
		if err := validateRelativePath(req.Files[0].Name); err != nil {
			return err
		}
		target = filepath.Join(req.Path, req.Files[0].Name)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmp := target + ".download"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.uploads[req.ID] = &uploadJob{
		id:         req.ID,
		targetPath: target,
		tmpPath:    tmp,
		file:       f,
	}
	m.mu.Unlock()
	return nil
}

// HandleIncomingResponse processes upload blocks/done sent by the controller to the host.
func (m *Manager) HandleIncomingResponse(resp *protocol.FileResponse, sendFn func(*protocol.Message) error) {
	if resp == nil {
		return
	}
	switch {
	case resp.Block != nil:
		m.mu.Lock()
		job := m.uploads[resp.Block.ID]
		m.mu.Unlock()
		if job == nil || job.file == nil {
			return
		}
		if len(resp.Block.Data) > 0 {
			if _, err := job.file.Write(resp.Block.Data); err != nil {
				_ = sendFn(fileErrMsg(resp.Block.ID, resp.Block.FileNum, err.Error()))
			}
		}

	case resp.Done != nil:
		m.mu.Lock()
		job := m.uploads[resp.Done.ID]
		delete(m.uploads, resp.Done.ID)
		m.mu.Unlock()
		if job == nil {
			return
		}
		_ = job.file.Close()
		if err := os.Rename(job.tmpPath, job.targetPath); err != nil {
			_ = os.Remove(job.tmpPath)
			_ = sendFn(fileErrMsg(resp.Done.ID, resp.Done.FileNum, err.Error()))
			return
		}
		_ = sendFn(fileDoneMsg(resp.Done.ID, resp.Done.FileNum))
	}
}

func validateBaseName(name string) error {
	if name == "" || strings.ContainsRune(name, 0) || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return fmt.Errorf("invalid file name %q", name)
	}
	return nil
}

func validateRelativePath(rel string) error {
	if rel == "" || strings.ContainsRune(rel, 0) || filepath.IsAbs(rel) {
		return fmt.Errorf("invalid relative path %q", rel)
	}
	cleaned := filepath.Clean(rel)
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path traversal rejected: %q", rel)
	}
	return nil
}

func fileErrMsg(id, fileNum int32, msg string) *protocol.Message {
	return &protocol.Message{
		FileResponse: &protocol.FileResponse{
			Error: &protocol.FileTransferError{
				ID:      id,
				Error:   msg,
				FileNum: fileNum,
			},
		},
	}
}

func fileDoneMsg(id, fileNum int32) *protocol.Message {
	return &protocol.Message{
		FileResponse: &protocol.FileResponse{
			Done: &protocol.FileTransferDone{
				ID:      id,
				FileNum: fileNum,
			},
		},
	}
}
