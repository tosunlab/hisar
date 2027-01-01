package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/session"
)

// attachmentTransferTimeout bounds one upload or download of a file of at most apitypes.MaxAttachmentSize bytes.
const attachmentTransferTimeout = 15 * time.Minute

// maxAttachmentRead is the most plaintext one readAttachmentRange returns: well within cliprotocol.MaxMessageSize once
// base64-encoded.
const maxAttachmentRead = 4 << 20

var (
	errAttachmentFilesUnavailable = errors.New("attaching files is not available here")
	errNotAFile                   = errors.New("choose a file, not a folder or a device")
	errAttachmentNotFound         = errors.New("attachment not found")
)

func convertToItemAttachments(attachments []item.Attachment) []ItemAttachment {
	if len(attachments) == 0 {
		return nil
	}
	itemAttachments := make([]ItemAttachment, 0, len(attachments))
	for _, attachment := range attachments {
		itemAttachments = append(itemAttachments, ItemAttachment{
			ID: attachment.ID, Name: attachment.Name, Size: attachment.Size, CreatedAt: attachment.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return itemAttachments
}

// attachmentTransfer is what an upload or download needs, taken under the mutex so the transfer itself runs without it.
type attachmentTransfer struct {
	session *session.Session
	vault   session.Vault
	epoch   uint64
	item    item.Item
}

func (s *Service) beginAttachmentTransfer(vaultID, itemID string, isWrite bool) (attachmentTransfer, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return attachmentTransfer{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	vault, err := s.findVault(ctx, vaultID)
	if err != nil {
		return attachmentTransfer{}, err
	}
	if isWrite && !apitypes.CanWriteItems(vault.Role) {
		return attachmentTransfer{}, errReadOnlyVault
	}
	if _, isLoaded := s.itemsByVaultID[vaultID]; !isLoaded {
		if _, err := s.readVaultItems(ctx, vault); err != nil {
			return attachmentTransfer{}, err
		}
	}
	cachedItem, err := s.findItem(vaultID, itemID)
	if err != nil {
		return attachmentTransfer{}, err
	}
	// The transfer uses the vault's ID and role only, never its key, which a lock clears.
	return attachmentTransfer{session: s.unlockedSession, vault: session.Vault{ID: vault.ID, Role: vault.Role}, epoch: s.sessionEpoch, item: *cachedItem}, nil
}

// AddAttachment asks for a file in a native dialog and attaches it to the item; the item is returned unchanged when the
// user cancels.
func (s *Service) AddAttachment(vaultID, itemID string) (ItemDetail, error) {
	if s.config.AttachmentFiles == nil {
		return ItemDetail{}, errAttachmentFilesUnavailable
	}
	path, err := s.config.AttachmentFiles.ChooseAttachmentToAdd()
	if err != nil {
		return ItemDetail{}, err
	}
	if path == "" {
		return s.GetItem(vaultID, itemID)
	}
	return AddAttachmentFile(s, vaultID, itemID, path, "")
}

// AddAttachmentFile attaches the file at path, named name, or by its file name when name is "" (the phones copy a
// chosen file into a temporary one and pass its original name). A function rather than a method so the desktop UI,
// which attaches files through AddAttachment's dialog, can't name a path.
func AddAttachmentFile(s *Service, vaultID, itemID, path, name string) (ItemDetail, error) {
	file, err := os.Open(path)
	if err != nil {
		return ItemDetail{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ItemDetail{}, err
	}
	if !info.Mode().IsRegular() {
		return ItemDetail{}, errNotAFile
	}
	if name == "" {
		name = filepath.Base(path)
	}
	return s.addAttachment(vaultID, itemID, name, info.Size(), file)
}

// AttachDroppedFiles attaches files dropped on the item's attachments, one after another, once the user confirmed them
// in a native dialog: the paths reach the backend through the web view, so a page could name any file, and only the
// user's answer in a dialog the page cannot click decides. A function rather than a method so the UI can't call it.
func AttachDroppedFiles(s *Service, vaultID, itemID string, paths []string) (ItemDetail, error) {
	if s.config.AttachmentFiles == nil {
		return ItemDetail{}, errAttachmentFilesUnavailable
	}
	if len(paths) == 0 {
		return s.GetItem(vaultID, itemID)
	}
	transfer, err := s.beginAttachmentTransfer(vaultID, itemID, true)
	if err != nil {
		return ItemDetail{}, err
	}
	if len(transfer.item.Details.Attachments)+len(paths) > apitypes.MaxAttachmentsPerItem {
		return ItemDetail{}, session.ErrTooManyAttachments
	}
	names := make([]string, 0, len(paths))
	for _, path := range paths {
		names = append(names, filepath.Base(path))
	}
	isConfirmed, err := s.config.AttachmentFiles.ConfirmDroppedFiles(transfer.item.Overview.Title, names)
	if err != nil || !isConfirmed {
		if err == nil {
			return s.GetItem(vaultID, itemID)
		}
		return ItemDetail{}, err
	}
	var detail ItemDetail
	for _, path := range paths {
		if detail, err = AddAttachmentFile(s, vaultID, itemID, path, ""); err != nil {
			return ItemDetail{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
	}
	return detail, nil
}

// addAttachment uploads the file without the mutex, then saves the item with it, as the user's edit would be saved. When
// the save fails, the upload is deleted.
func (s *Service) addAttachment(vaultID, itemID, name string, size int64, content io.Reader) (ItemDetail, error) {
	name, err := item.NormalizeAttachmentName(name)
	if err != nil {
		return ItemDetail{}, err
	}
	if size > apitypes.MaxAttachmentSize {
		return ItemDetail{}, session.ErrAttachmentTooLarge
	}
	transfer, err := s.beginAttachmentTransfer(vaultID, itemID, true)
	if err != nil {
		return ItemDetail{}, err
	}
	if len(transfer.item.Details.Attachments) >= apitypes.MaxAttachmentsPerItem {
		return ItemDetail{}, session.ErrTooManyAttachments
	}
	ctx, cancel := context.WithTimeout(context.Background(), attachmentTransferTimeout)
	defer cancel()
	progress := s.newAttachmentProgress(AttachmentProgress{VaultID: vaultID, ItemID: itemID, Name: name, Direction: "upload", Total: size})
	attachment, err := transfer.session.UploadAttachment(ctx, &transfer.vault, itemID, name, size, &progressReader{reader: content, progress: progress})
	if err != nil {
		return ItemDetail{}, convertError(err)
	}
	detail, err := s.saveWithAttachments(transfer.epoch, vaultID, itemID, func(attachments []item.Attachment) ([]item.Attachment, error) {
		if len(attachments) >= apitypes.MaxAttachmentsPerItem {
			return nil, session.ErrTooManyAttachments
		}
		return append(slices.Clone(attachments), attachment), nil
	})
	if err != nil {
		_ = transfer.session.Client.DeleteAttachment(context.WithoutCancel(ctx), vaultID, attachment.ID)
		return ItemDetail{}, err
	}
	return detail, nil
}

// saveWithAttachments saves the cached item with the attachments change returns, in the session the transfer began in.
func (s *Service) saveWithAttachments(epoch uint64, vaultID, itemID string, change func([]item.Attachment) ([]item.Attachment, error)) (ItemDetail, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireSessionEpoch(epoch); err != nil {
		return ItemDetail{}, err
	}
	s.noteActivity()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	vault, err := s.findVault(ctx, vaultID)
	if err != nil {
		return ItemDetail{}, err
	}
	cachedItem, err := s.findItem(vaultID, itemID)
	if err != nil {
		return ItemDetail{}, err
	}
	vaultItem := *cachedItem
	if vaultItem.Details.Attachments, err = change(cachedItem.Details.Attachments); err != nil {
		return ItemDetail{}, err
	}
	if err := s.saveSessionItem(ctx, vault, &vaultItem); err != nil {
		return ItemDetail{}, convertError(err)
	}
	s.replaceCachedItem(vaultID, vaultItem)
	return s.describeItem(&vaultItem), nil
}

// RemoveAttachment saves the item without the attachment, then deletes the file from the server. A deletion that fails
// leaves the file on the server, unreachable, until the item is deleted.
func (s *Service) RemoveAttachment(vaultID, itemID, attachmentID string) (ItemDetail, error) {
	transfer, err := s.beginAttachmentTransfer(vaultID, itemID, true)
	if err != nil {
		return ItemDetail{}, err
	}
	detail, err := s.saveWithAttachments(transfer.epoch, vaultID, itemID, func(attachments []item.Attachment) ([]item.Attachment, error) {
		index := slices.IndexFunc(attachments, func(attachment item.Attachment) bool { return attachment.ID == attachmentID })
		if index < 0 {
			return nil, errAttachmentNotFound
		}
		return slices.Delete(slices.Clone(attachments), index, index+1), nil
	})
	if err != nil {
		return ItemDetail{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = transfer.session.Client.DeleteAttachment(ctx, vaultID, attachmentID)
	return detail, nil
}

func findAttachment(vaultItem *item.Item, attachmentID string) (item.Attachment, error) {
	index := slices.IndexFunc(vaultItem.Details.Attachments, func(attachment item.Attachment) bool { return attachment.ID == attachmentID })
	if index < 0 {
		return item.Attachment{}, errAttachmentNotFound
	}
	return vaultItem.Details.Attachments[index], nil
}

// SaveAttachment asks where to save the attachment in a native dialog and saves it there; "" when the user cancels.
func (s *Service) SaveAttachment(vaultID, itemID, attachmentID string) (string, error) {
	if s.config.AttachmentFiles == nil {
		return "", errAttachmentFilesUnavailable
	}
	transfer, err := s.beginAttachmentTransfer(vaultID, itemID, false)
	if err != nil {
		return "", err
	}
	attachment, err := findAttachment(&transfer.item, attachmentID)
	if err != nil {
		return "", err
	}
	// The name comes from the item, which any editor of the vault writes: the dialog only proposes a plain file name.
	fileName, err := item.NormalizeAttachmentName(attachment.Name)
	if err != nil {
		fileName = "attachment"
	}
	path, err := s.config.AttachmentFiles.ChooseAttachmentSavePath(fileName)
	if err != nil || path == "" {
		return "", err
	}
	if err := SaveAttachmentToFile(s, vaultID, itemID, attachmentID, path); err != nil {
		return "", err
	}
	s.mutex.Lock()
	s.savedAttachmentPaths = append(s.savedAttachmentPaths, path)
	s.mutex.Unlock()
	return path, nil
}

// RevealSavedAttachment shows, in Finder or the file manager, a file SaveAttachment saved in this run of the app; any
// other path is refused, so the UI can't have the app open folders it names.
func (s *Service) RevealSavedAttachment(path string) error {
	if s.config.AttachmentFiles == nil {
		return errAttachmentFilesUnavailable
	}
	s.mutex.Lock()
	isSaved := slices.Contains(s.savedAttachmentPaths, path)
	s.mutex.Unlock()
	if !isSaved {
		return errors.New("save the attachment first")
	}
	return s.config.AttachmentFiles.RevealFile(path)
}

// SaveAttachmentToDirectory saves the attachment into directory under its own name, made a plain file name, and returns
// the path: the phones save into a temporary directory of their own and hand the file to the share sheet or Quick Look,
// then delete it. A function rather than a method, like SaveAttachmentToFile.
func SaveAttachmentToDirectory(s *Service, vaultID, itemID, attachmentID, directory string) (string, error) {
	transfer, err := s.beginAttachmentTransfer(vaultID, itemID, false)
	if err != nil {
		return "", err
	}
	attachment, err := findAttachment(&transfer.item, attachmentID)
	if err != nil {
		return "", err
	}
	fileName, err := item.NormalizeAttachmentName(attachment.Name)
	if err != nil {
		fileName = "attachment"
	}
	path := filepath.Join(directory, fileName)
	if _, err := os.Lstat(path); err == nil {
		return "", fmt.Errorf("%s already exists", path)
	}
	return path, SaveAttachmentToFile(s, vaultID, itemID, attachmentID, path)
}

// SaveAttachmentToFile downloads and verifies the attachment into a new file beside path, readable by the user only, and
// then renames it to path, so path never holds a partial or unverified file. A function rather than a method so the
// desktop UI, which saves through SaveAttachment's dialog, can't name a path.
func SaveAttachmentToFile(s *Service, vaultID, itemID, attachmentID, path string) error {
	transfer, err := s.beginAttachmentTransfer(vaultID, itemID, false)
	if err != nil {
		return err
	}
	attachment, err := findAttachment(&transfer.item, attachmentID)
	if err != nil {
		return err
	}
	progress := s.newAttachmentProgress(AttachmentProgress{
		VaultID: vaultID, ItemID: itemID, AttachmentID: attachment.ID, Name: attachment.Name, Direction: "download", Total: attachment.Size,
	})
	return writeAttachmentFile(path, func(file io.Writer) error {
		ctx, cancel := context.WithTimeout(context.Background(), attachmentTransferTimeout)
		defer cancel()
		return convertError(transfer.session.DownloadAttachment(ctx, &transfer.vault, itemID, attachment, &progressWriter{writer: file, progress: progress}))
	})
}

// writeAttachmentFile writes a temporary file with mode 0600 in path's directory and renames it to path once write
// succeeds; on failure the temporary file is removed.
func writeAttachmentFile(path string, write func(io.Writer) error) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".hisar-attachment-*")
	if err != nil {
		return err
	}
	isSaved := false
	defer func() {
		if !isSaved {
			file.Close()
			os.Remove(file.Name())
		}
	}()
	if err := file.Chmod(0o600); err != nil {
		return err
	}
	if err := write(file); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}
	isSaved = true
	return nil
}

// readAttachmentRange returns up to maxAttachmentRead bytes of the attachment from offset, for hisar through the app.
func (s *Service) readAttachmentRange(vaultID, itemID, attachmentID string, offset int64) ([]byte, item.Attachment, error) {
	transfer, err := s.beginAttachmentTransfer(vaultID, itemID, false)
	if err != nil {
		return nil, item.Attachment{}, err
	}
	attachment, err := findAttachment(&transfer.item, attachmentID)
	if err != nil {
		return nil, item.Attachment{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), attachmentTransferTimeout)
	defer cancel()
	data, err := transfer.session.ReadAttachmentRange(ctx, &transfer.vault, itemID, attachment, offset, maxAttachmentRead)
	if err != nil {
		return nil, item.Attachment{}, convertError(err)
	}
	if err := s.checkSessionEpoch(transfer.epoch); err != nil {
		clear(data)
		return nil, item.Attachment{}, err
	}
	return data, attachment, nil
}

// addAttachmentData attaches a file hisar sent through the app.
func (s *Service) addAttachmentData(vaultID, itemID, name string, data []byte) (ItemDetail, error) {
	return s.addAttachment(vaultID, itemID, name, int64(len(data)), bytes.NewReader(data))
}

// SetAttachmentProgress replaces Config.OnAttachmentProgress, for the phones, which set their listener after New. A
// function rather than a method so the desktop UI can't call it.
func SetAttachmentProgress(s *Service, report func(AttachmentProgress)) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.config.OnAttachmentProgress = report
}

// attachmentProgressStep is how many bytes pass between two progress reports.
const attachmentProgressStep = 1 << 20

// attachmentProgressReporter reports one transfer's progress to Config.OnAttachmentProgress.
type attachmentProgressReporter struct {
	report     func(AttachmentProgress)
	progress   AttachmentProgress
	reportedAt int64
}

func (s *Service) newAttachmentProgress(progress AttachmentProgress) *attachmentProgressReporter {
	s.mutex.Lock()
	report := s.config.OnAttachmentProgress
	s.mutex.Unlock()
	reporter := &attachmentProgressReporter{report: report, progress: progress, reportedAt: -1}
	reporter.add(0)
	return reporter
}

func (reporter *attachmentProgressReporter) add(byteCount int) {
	if reporter.report == nil {
		return
	}
	reporter.progress.Done += int64(byteCount)
	if reporter.reportedAt < 0 || reporter.progress.Done-reporter.reportedAt >= attachmentProgressStep || reporter.progress.Done == reporter.progress.Total {
		if reporter.reportedAt == reporter.progress.Done {
			return
		}
		reporter.reportedAt = reporter.progress.Done
		reporter.report(reporter.progress)
	}
}

type progressReader struct {
	reader   io.Reader
	progress *attachmentProgressReporter
}

func (reader *progressReader) Read(buffer []byte) (int, error) {
	count, err := reader.reader.Read(buffer)
	reader.progress.add(count)
	return count, err
}

type progressWriter struct {
	writer   io.Writer
	progress *attachmentProgressReporter
}

func (writer *progressWriter) Write(buffer []byte) (int, error) {
	count, err := writer.writer.Write(buffer)
	writer.progress.add(count)
	return count, err
}
