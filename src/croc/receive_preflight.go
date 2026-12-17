package croc

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"strings"
	"time"

	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/receivefs"
	"github.com/schollz/croc/v11/src/termui"
)

type receiveDecision struct {
	requested, fresh, pending bool
	replaced                  bool         // a file of another size is there
	ask                       bool         // the user has to be asked first
	key                       string       // partialKey of the file, in the pipeline
	partial                   *partialFile // what this run has received of it already
}

// destinationState is what there is at the destination of a file.
type destinationState struct {
	info os.FileInfo // nil: nothing
	hash []byte      // of a regular file as long as the one offered
	err  error
}

// receivesNothing tells whether a file needs no decision any more.
func (c *Client) receivesNothing(index int) bool {
	_, done := c.FilesHasFinished[index]
	return done || c.FilesToTransfer[index].declined || c.FilesToTransfer[index].skipReason != nil
}

// verifiedHash returns the hash of a file that an earlier attempt of this run
// has received and checked.
func (c *Client) verifiedHash(index int) []byte {
	if index >= len(c.bundles.identities) {
		return nil
	}
	received, ok := c.bundleCommitted[c.bundles.identities[index]]
	if !ok || !c.FilesToTransfer[index].Prepared || !bytes.Equal(received.Hash, c.FilesToTransfer[index].Hash) {
		return nil
	}
	return received.Hash
}

// inspectDestination looks at the destination of a file. It changes nothing, so
// that several files can be inspected at once. verified is the hash that the
// destination had when this run wrote it; while its size and time are the same
// it is not read again.
func (c *Client) inspectDestination(file FileInfo, verified []byte) (state destinationState) {
	root, err := c.receiveFilesystem()
	if err != nil {
		return destinationState{err: err}
	}
	destination := path.Join(file.FolderRemote, file.Name)
	if err = root.RejectSymlinkPath(path.Dir(destination)); err != nil {
		return destinationState{err: err}
	}
	stat, err := root.Lstat(destination)
	if os.IsNotExist(err) {
		return destinationState{}
	}
	if err != nil {
		return destinationState{err: err}
	}
	state.info = stat
	if file.Size <= 0 || file.Symlink != "" || !stat.Mode().IsRegular() || stat.Size() != file.Size {
		return state
	}
	// File systems round times, NTFS to 100 ns.
	if verified != nil && stat.ModTime().Sub(file.ModTime).Abs() < time.Microsecond {
		state.hash = verified
		return state
	}
	state.hash, err = c.hashReceiveFile(c.clientContext(), destination, c.Options.HashAlgorithm, receiveFileHash)
	if err != nil {
		state.err = fmt.Errorf("hash existing destination %q: %w", destination, err)
	}
	return state
}

// Only user consent is cached. Disk contents are checked again after reception,
// so verification never depends on invalidating a planning cache.
func (c *Client) preflightReceiveFile(index int) (receiveDecision, error) {
	if c.receivesNothing(index) {
		return receiveDecision{}, nil
	}
	if c.progressiveHashActive() && !c.FilesToTransfer[index].Prepared {
		return receiveDecision{pending: true}, nil
	}
	return c.decideReceiveFile(index, c.inspectDestination(c.FilesToTransfer[index], nil), true)
}

// decideReceiveFile decides whether to receive a file, given what there is at
// its destination. It asks the user where that is necessary, unless mayAsk is
// false.
func (c *Client) decideReceiveFile(index int, state destinationState, mayAsk bool) (receiveDecision, error) {
	if state.err != nil {
		return receiveDecision{}, state.err
	}
	file := c.FilesToTransfer[index]
	root, err := c.receiveFilesystem()
	if err != nil {
		return receiveDecision{}, err
	}
	destination := path.Join(file.FolderRemote, file.Name)
	stat := state.info
	exists := stat != nil
	retained := false
	if index < len(c.bundles.identities) {
		_, retained = c.bundleCommitted[c.bundles.identities[index]]
	}
	matches := false
	if state.hash != nil {
		matches = bytes.Equal(state.hash, file.Hash)
		if matches && c.progressiveHashActive() {
			known, exact, pending := c.exactHashDecision(index)
			switch {
			case known:
				matches = exact
			case pending:
				return receiveDecision{pending: true}, nil
			default:
				if err := c.beginExactHash(index, destination); err != nil {
					return receiveDecision{}, err
				}
				return receiveDecision{pending: true}, nil
			}
		}
	}
	if exists && retained && file.Size == 0 && file.Symlink == "" && stat.Mode().IsRegular() && stat.Size() == 0 {
		matches = true
	}
	if exists && retained && file.Symlink != "" && stat.Mode()&os.ModeSymlink != 0 {
		target, err := root.Readlink(destination)
		if err != nil {
			return receiveDecision{}, err
		}
		cleanTarget, targetErr := receivefs.NormalizeSymlinkTarget(file.FolderRemote, file.Symlink)
		matches = targetErr == nil && target == cleanTarget
	}
	if matches {
		if c.FilesHasFinished == nil {
			c.FilesHasFinished = make(map[int]struct{})
		}
		c.FilesHasFinished[index] = struct{}{}
		if !retained && !c.receiverWroteFile(index) {
			c.numberOfUnchangedFiles++
		}
		if !file.ModTime.IsZero() && file.Symlink == "" {
			if err := root.Chtimes(destination, file.ModTime, file.ModTime); err != nil {
				log.Warnf("chtimes: %v", err)
			}
		}
		return receiveDecision{}, nil
	}
	textArtifact := c.Options.SendingText && strings.HasPrefix(path.Base(file.Name), "croc-stdin-")
	if exists && !textArtifact && c.Options.Rename && !c.receiverWroteFile(index) {
		name, err := c.unusedReceiveName(root, index)
		if err != nil {
			return receiveDecision{}, err
		}
		output, color := termui.Output(os.Stderr)
		fmt.Fprintf(output, "Receiving %s as %s\n", quotedFilename(file.Name, color), quotedFilename(name, color))
		c.FilesToTransfer[index].Name = name
		return receiveDecision{requested: true, fresh: true}, nil
	}
	if exists && !textArtifact && !c.Options.Overwrite && !c.Options.Rename && !c.receiveChoices[index] {
		if !mayAsk {
			return receiveDecision{ask: true}, nil
		}
		accepted, err := c.askReceiveOverwrite(c.clientContext(), root, file, file.Size > 0 && file.Symlink == "" && stat.Mode().IsRegular())
		if err != nil {
			return receiveDecision{}, err
		}
		if !accepted {
			c.FilesToTransfer[index].declined = true
			return receiveDecision{}, nil
		}
		if c.receiveChoices == nil {
			c.receiveChoices = make(map[int]bool)
		}
		c.receiveChoices[index] = true
	}
	return receiveDecision{requested: true, fresh: !exists, replaced: exists && stat.Size() != file.Size}, nil
}

func (c *Client) unusedReceiveName(root *receivefs.Root, index int) (string, error) {
	file := c.FilesToTransfer[index]
	reserved := make(map[string]bool, len(c.FilesToTransfer))
	for i, other := range c.FilesToTransfer {
		if i != index {
			reserved[receivefs.CollisionKey(path.Join(other.FolderRemote, other.Name))] = true
		}
	}
	ext := path.Ext(file.Name)
	base := strings.TrimSuffix(file.Name, ext)
	for n := 1; ; n++ {
		name := fmt.Sprintf("%s (%d)%s", base, n, ext)
		destination := path.Join(file.FolderRemote, name)
		if reserved[receivefs.CollisionKey(destination)] {
			continue
		}
		if _, err := root.Lstat(destination); os.IsNotExist(err) {
			return name, nil
		} else if err != nil {
			return "", err
		}
	}
}
