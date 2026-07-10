// s3_actions.go — the S3 panel's `m` actions menu (contract §2.12).
package ui

import (
	"context"
	"fmt"
	"time"

	"github.com/jesseduffield/gocui"

	"github.com/noelruault/lazyaws/apps/aws"
	"github.com/noelruault/lazyaws/ui/types"
)

// handleS3ActionsMenu opens the `m` menu for the selected bucket.
func (gui *Gui) handleS3ActionsMenu(g *gocui.Gui, v *gocui.View) error {
	bucket, err := gui.Panels.S3.GetSelectedItem()
	if err != nil {
		return nil
	}

	items := []*types.MenuItem{
		{Label: "Abort stuck multipart uploads", OnPress: func() error { return gui.handleS3AbortMultipartUploads(bucket) }},
	}

	return gui.Menu(CreateMenuOptions{Title: "S3 actions", Items: items})
}

// handleS3AbortMultipartUploads fetches and lists in-progress multipart uploads,
// allowing the user to abort them. If there are no uploads, shows a message.
func (gui *Gui) handleS3AbortMultipartUploads(bucket *aws.Bucket) error {
	gen := gui.Gen
	return gui.WithWaitingStatus("loading multipart uploads", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		uploads, err := gui.Client.ListMultipartUploads(ctx, bucket.Name)
		if gen != gui.Gen {
			return nil
		}
		if err != nil {
			return err
		}
		if len(uploads) == 0 {
			return gui.createErrorPanel("No in-progress multipart uploads")
		}

		// Build menu items for each upload
		var items []*types.MenuItem
		for _, u := range uploads {
			upload := u // capture for closure
			items = append(items, &types.MenuItem{
				Label: fmt.Sprintf("%s (initiated %s)", upload.Key, upload.Initiated),
				OnPress: func() error {
					return gui.createConfirmationPanel(
						"Abort multipart upload",
						fmt.Sprintf("Abort upload of %s?", upload.Key),
						func(g *gocui.Gui, v *gocui.View) error {
							return gui.WithWaitingStatus("aborting multipart upload", func() error {
								ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
								defer cancel()
								return gui.Client.AbortMultipartUpload(ctx, bucket.Name, upload.Key, upload.UploadID)
							})
						},
						nil,
					)
				},
			})
		}

		return gui.Menu(CreateMenuOptions{Title: "Multipart uploads", Items: items})
	})
}
