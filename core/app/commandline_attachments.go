package app

import (
	"fmt"

	"github.com/tryhisar/hisar/core/cliprotocol"
)

// answerAttachmentRequest reads, adds and removes an item's files for hisar. These requests are not open to agent
// harnesses, whose sessions answer only the requests their approvals describe.
func (bridge *CommandLineBridge) answerAttachmentRequest(request *cliprotocol.Request) (any, error) {
	if request.VaultID == "" || request.ItemID == "" {
		return nil, cliprotocol.NewError(cliprotocol.ErrorInvalidRequest, "name the vault and the item")
	}
	if _, err := bridge.getItem(request.VaultID, request.ItemID); err != nil {
		return nil, err
	}
	s := bridge.service
	switch request.Type {
	case cliprotocol.TypeReadAttachment:
		data, attachment, err := s.readAttachmentRange(request.VaultID, request.ItemID, request.AttachmentID, request.Offset)
		if err != nil {
			return nil, err
		}
		return cliprotocol.AttachmentDataResult{Data: data, Size: attachment.Size}, nil
	case cliprotocol.TypeAddAttachment:
		if len(request.Data) > cliprotocol.MaxAttachmentAddSize {
			return nil, cliprotocol.NewError(cliprotocol.ErrorInvalidRequest,
				fmt.Sprintf("through the Hisar app, hisar attaches files of at most %d MiB; attach larger files in the app", cliprotocol.MaxAttachmentAddSize>>20))
		}
		detail, err := s.addAttachmentData(request.VaultID, request.ItemID, request.Name, request.Data)
		if err != nil {
			return nil, err
		}
		return cliprotocol.ItemResult{Item: convertToCommandLineItem(detail)}, nil
	default:
		detail, err := s.RemoveAttachment(request.VaultID, request.ItemID, request.AttachmentID)
		if err != nil {
			return nil, err
		}
		return cliprotocol.ItemResult{Item: convertToCommandLineItem(detail)}, nil
	}
}
