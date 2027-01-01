package mattermost

import (
	"cmp"
	"context"
	"errors"
	"mime"
	"net/http"
	"slices"

	"github.com/human-in-command/visum/internal/connectors"
	"github.com/human-in-command/visum/internal/connectors/wire"
	"github.com/human-in-command/visum/internal/core"
)

const defaultAttachmentMaxBytes int64 = 25 << 20

func (c *Connector) checkedPost(ctx context.Context, channelRef, ref string) (*mmPost, error) {
	channelID, postID, ok := parseSendTarget(ref)
	if !ok || postID == "" {
		return nil, c.invalidTarget(ref)
	}
	if channelRef != "" && channelRef != chatRef(channelID) {
		return nil, nil
	}
	var post mmPost
	if err := c.getJSON(ctx, postsPath+"/"+postID, nil, &post); err != nil {
		var ce *core.ConnectorError
		if errors.As(err, &ce) && ce.Status == http.StatusNotFound {
			return nil, nil
		}
		return nil, err
	}
	if post.ID != postID || post.ChannelID != channelID || post.DeleteAt > 0 {
		return nil, nil
	}
	return &post, nil
}

func (c *Connector) ReadTeamChannelMessage(ctx context.Context, channelRef, ref, _ string) (*core.SourceMessage, error) {
	if _, ok := parseChatRef(channelRef); !ok {
		return nil, nil
	}
	post, err := c.checkedPost(ctx, channelRef, ref)
	if err != nil || post == nil {
		return nil, err
	}
	owner, err := c.ownerDetails(ctx)
	if err != nil {
		return nil, err
	}
	msg, ok := parsePost(*post, post.ChannelID, core.ChannelTypeTeam, owner.rawID, owner.username, c.cachedUser)
	if !ok {
		return nil, nil
	}
	return &msg, nil
}

func (c *Connector) ListAttachments(ctx context.Context, ref string) ([]core.SourceFile, error) {
	return c.postFiles(ctx, "", ref)
}

func (c *Connector) postFiles(ctx context.Context, channelRef, ref string) ([]core.SourceFile, error) {
	post, err := c.checkedPost(ctx, channelRef, ref)
	if err != nil {
		return nil, err
	}
	if post == nil {
		return nil, c.attachmentNotFound()
	}
	return post.files(), nil
}

func (c *Connector) ReadAttachment(ctx context.Context, query core.AttachmentQuery) (core.AttachmentContent, error) {
	files, err := c.postFiles(ctx, query.ChannelRef, query.MessageRef)
	if err != nil {
		return core.AttachmentContent{}, err
	}
	index := slices.IndexFunc(files, func(f core.SourceFile) bool { return f.ID == query.FileID })
	if index < 0 {
		return core.AttachmentContent{}, c.attachmentNotFound()
	}
	file := files[index]
	limit := query.MaxBytes
	if limit <= 0 {
		limit = defaultAttachmentMaxBytes
	}
	if file.Size > limit {
		return core.AttachmentContent{}, &core.ConnectorError{
			Code:   core.CodeExternal,
			Reason: c.tr.T("msg.rest.response_too_large", core.IntParam("max", limit)),
		}
	}
	resp, err := c.http.Do(ctx, connectors.Request{
		Method:     http.MethodGet,
		URL:        c.endpoint("/files/"+file.ID, nil),
		Credential: c.settings.credential,
		MaxBytes:   limit,
		ReadOnly:   true,
	})
	if err != nil {
		return core.AttachmentContent{}, mapHTTPStatus(err, resp)
	}
	if _, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); err == nil && params["filename"] != "" {
		file.Name = wire.SafeFileName(params["filename"])
	}
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	return core.AttachmentContent{
		Name:    file.Name,
		Type:    cmp.Or(file.Type, mediaType, "application/octet-stream"),
		Content: resp.Body,
	}, nil
}

func (c *Connector) attachmentNotFound() error {
	return &core.ConnectorError{
		Code:   "not_found",
		Status: http.StatusNotFound,
		Reason: c.tr.M("msg.mattermost.attachment_not_found"),
	}
}
