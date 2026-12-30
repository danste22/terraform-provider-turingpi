package bmcapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
)

// Upload is a file to stream to the board.
type Upload struct {
	Name string
	Size int64
	Body io.Reader
}

// Progress is told how far a transfer is.
type Progress func(written, total int64)

// Flash writes an image to a node and waits until it is written. The node must
// be off. With upload nil, the board fetches params.File itself.
func (b *Board) Flash(ctx context.Context, params StartFlashParams, upload *Upload, progress Progress) error {
	if upload != nil {
		params.File, params.Length = upload.Name, &upload.Size
	}
	resp, err := b.StartFlashWithResponse(ctx, &params)
	return b.transfer(ctx, resp, err, upload, progress)
}

// Upgrade stages a BMC firmware image for the next boot. With upload nil,
// params.File is a path on the BMC and params.Local must be set.
func (b *Board) Upgrade(ctx context.Context, params StartFirmwareUpgradeParams, upload *Upload, progress Progress) error {
	if upload != nil {
		params.File, params.Length = upload.Name, &upload.Size
	}
	resp, err := b.StartFirmwareUpgradeWithResponse(ctx, &params)
	return b.transfer(ctx, resp, err, upload, progress)
}

func (b *Board) transfer(ctx context.Context, started answer, err error, upload *Upload, progress Progress) error {
	if upload == nil {
		err = Done(started, err)
	} else {
		var handle *TransferHandle
		if handle, err = fromText[TransferHandle](started, err); err == nil {
			err = b.upload(ctx, handle.Handle, upload)
		}
	}
	if err != nil {
		return err
	}
	return b.waitForTransfer(ctx, progress)
}

// upload streams the file inside a multipart body of known length, because bmcd
// compares the length with the one that was announced.
func (b *Board) upload(ctx context.Context, handle int, file *Upload) error {
	var envelope bytes.Buffer
	form := multipart.NewWriter(&envelope)
	if _, err := form.CreateFormFile("file", file.Name); err != nil {
		return err
	}
	head := bytes.Clone(envelope.Bytes())
	envelope.Reset()
	if err := form.Close(); err != nil {
		return err
	}
	body := io.MultiReader(bytes.NewReader(head), file.Body, &envelope)
	length := int64(len(head)) + file.Size + int64(envelope.Len())
	err := Done(b.UploadWithBodyWithResponse(ctx, handle, form.FormDataContentType(), body,
		func(_ context.Context, r *http.Request) error {
			r.ContentLength = length
			return nil
		}))
	if err != nil {
		// The board would otherwise wait for the rest and refuse a new attempt.
		_ = Done(b.PostUploadCancelWithResponse(context.WithoutCancel(ctx), handle))
		return fmt.Errorf("uploading %s: %w", file.Name, err)
	}
	return nil
}

func (b *Board) waitForTransfer(ctx context.Context, progress Progress) error {
	last := errors.New("still running")
	for {
		status, err := b.transferStatus(ctx)
		switch {
		case err != nil:
			if errors.Is(err, errNoTransfer) || errors.Is(err, ErrCredentials) {
				return err
			}
			if ctx.Err() == nil {
				last = err
			}
		case status.Error != nil:
			return fmt.Errorf("the board reports: %s", *status.Error)
		case status.Done != nil:
			return nil
		case status.Transferring != nil && progress != nil:
			progress(status.Transferring.BytesWritten, status.Transferring.Size)
		}
		if err := pause(ctx, 2*b.options.Poll); err != nil {
			return fmt.Errorf("gave up waiting for the transfer: %w (last seen: %w)", err, last)
		}
	}
}

var errNoTransfer = errors.New("the board knows of no transfer; it may have restarted")

func (b *Board) transferStatus(ctx context.Context) (*TransferStatus, error) {
	resp, err := b.GetTransferStatusWithResponse(ctx)
	if err := Done(resp, err); err != nil {
		return nil, err
	}
	if string(bytes.TrimSpace(resp.GetBody())) == `"Ready"` {
		return nil, errNoTransfer
	}
	return fromText[TransferStatus](resp, nil)
}
