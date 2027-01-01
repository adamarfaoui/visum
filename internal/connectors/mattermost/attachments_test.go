package mattermost

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/human-in-command/visum/internal/connectors/contracttest"
	"github.com/human-in-command/visum/internal/core"
)

const filePost = `{"id":"p1","channel_id":"ch1","create_at":1000,"file_ids":["f1"],
 "metadata":{"files":[{"id":"f1","name":"../plan.pdf","mime_type":"application/pdf","size":4}]}}`

func TestPostFiles(t *testing.T) {
	plan := core.SourceFile{ID: "f1", Name: "plan.pdf", Type: "application/pdf", Size: 4}
	for _, tc := range []struct {
		name, payload, body string
		want                []core.SourceFile
	}{
		{"only file", filePost, "", []core.SourceFile{plan}},
		{"text and two files", `{"id":"p1","channel_id":"ch1","create_at":1000,"message":"See both","file_ids":["f1","f2"],
    "metadata":{"files":[{"id":"f2","name":"map.png","mime_type":"image/png","size":9},
    {"id":"f1","name":"plan.pdf","mime_type":"application/pdf","size":4}]}}`,
			"See both", []core.SourceFile{plan, {ID: "f2", Name: "map.png", Type: "image/png", Size: 9}}},
		{"IDs only", `{"id":"p1","channel_id":"ch1","create_at":1000,"file_ids":["f1","f1"]}`, "", []core.SourceFile{{ID: "f1", Name: "f1"}}},
		{"deleted, invalid and unrelated files", `{"id":"p1","channel_id":"ch1","create_at":1000,"file_ids":["gone","../bad","f1"],
 "metadata":{"files":[{"id":"gone","delete_at":123},{"id":"other"}]}}`, "", []core.SourceFile{{ID: "f1", Name: "f1"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var post mmPost
			if err := json.Unmarshal([]byte(tc.payload), &post); err != nil {
				t.Fatal(err)
			}
			msg, ok := parsePost(post, "", core.ChannelTypeTeam, "", "", nil)
			if !ok || msg.Body != tc.body || !msg.HasAttachments || !slices.Equal(msg.Attachments, tc.want) {
				t.Fatalf("body=%q hasAttachments=%v files=%+v", msg.Body, msg.HasAttachments, msg.Attachments)
			}
		})
	}
}

func attachmentConnector(t *testing.T, exchanges ...contracttest.Exchange) *Connector {
	t.Helper()
	tape := contracttest.NewTape(exchanges...)
	c, err := openTestConnector(t, map[string]string{settingURL: testBaseURL, settingToken: testToken}, tape)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if problems := tape.Problems(); len(problems) > 0 {
			t.Errorf("unexpected HTTP calls: %v", problems)
		}
	})
	return c
}

func fetchPost(payload string) contracttest.Exchange {
	return contracttest.Exchange{Method: http.MethodGet, URL: testBaseURL + "/api/v4/posts/p1", Status: http.StatusOK, JSON: json.RawMessage(payload)}
}

func TestMattermostAttachments(t *testing.T) {
	ctx := context.Background()
	query := core.AttachmentQuery{MessageRef: "mm:ch1:p1", FileID: "f1", MaxBytes: 4}
	download := contracttest.Exchange{Method: http.MethodGet, URL: testBaseURL + "/api/v4/files/f1", Status: http.StatusOK, Text: "data"}
	c := attachmentConnector(t, fetchPost(filePost), fetchPost(filePost), download)
	if !c.Capabilities().SupportsAttachments {
		t.Fatal("missing attachment capability")
	}
	files, err := c.ListAttachments(ctx, query.MessageRef)
	if err != nil || len(files) != 1 || files[0] != (core.SourceFile{ID: "f1", Name: "plan.pdf", Size: 4, Type: "application/pdf"}) {
		t.Fatalf("files=%+v err=%v", files, err)
	}
	content, err := c.ReadAttachment(ctx, query)
	if err != nil || content.Name != "plan.pdf" || content.Type != "application/pdf" || string(content.Content) != "data" {
		t.Fatalf("content=%+v err=%v", content, err)
	}
}

func TestTeamPostAttachments(t *testing.T) {
	ctx := context.Background()
	channel, ref := "mm:ch1", "mm:ch1:p1"
	post := strings.Replace(filePost, `"id":"p1"`, `"id":"p1","user_id":"u1","root_id":"root"`, 1)
	c := attachmentConnector(t, fetchPost(post), contracttest.Exchange{
		Method: http.MethodGet, URL: testBaseURL + "/api/v4/users/me", Status: http.StatusOK, JSON: json.RawMessage(`{"id":"u1"}`),
	}, fetchPost(post), contracttest.Exchange{
		Method: http.MethodGet, URL: testBaseURL + "/api/v4/files/f1", Status: http.StatusOK, Text: "data",
	})
	msg, err := c.ReadTeamChannelMessage(ctx, channel, ref, "mm:ch1:root")
	if err != nil || msg == nil || msg.ChannelRef != channel || msg.Ref != ref || !msg.FromOwner || !msg.HasAttachments || len(msg.Attachments) != 1 {
		t.Fatalf("team post=%+v err=%v", msg, err)
	}
	content, err := c.ReadAttachment(ctx, core.AttachmentQuery{
		ChannelType: core.ChannelTypeTeam, ChannelRef: channel, MessageRef: ref, ParentRef: msg.ReplyToRef, FileID: msg.Attachments[0].ID,
	})
	if err != nil || string(content.Content) != "data" {
		t.Fatalf("content=%+v err=%v", content, err)
	}
}

func TestMissingTeamPost(t *testing.T) {
	missing := fetchPost("{}")
	missing.Status = http.StatusNotFound
	for _, reply := range []contracttest.Exchange{missing, fetchPost(`{"id":"p1","channel_id":"ch2","create_at":1000}`), fetchPost(`{"id":"p1","channel_id":"ch1","delete_at":1000}`)} {
		c := attachmentConnector(t, reply)
		msg, err := c.ReadTeamChannelMessage(context.Background(), "mm:ch1", "mm:ch1:p1", "")
		if msg != nil || err != nil {
			t.Fatalf("missing team post=%+v err=%v", msg, err)
		}
	}
}

func TestAttachmentMembership(t *testing.T) {
	for _, payload := range []string{
		`{"id":"p1","channel_id":"ch1","file_ids":["other"]}`,
		`{"id":"p1","channel_id":"ch1","metadata":{"files":[{"id":"f1"}]}}`,
		`{"id":"p1","channel_id":"ch1","file_ids":["f1"],"metadata":{"files":[{"id":"f1","delete_at":1}]}}`,
		`{"id":"p1","channel_id":"ch1","file_ids":[],"metadata":{"files":[{"id":"f1"}]}}`,
		`{"id":"p2","channel_id":"ch1","file_ids":["f1"]}`,
		`{"id":"p1","channel_id":"ch2","file_ids":["f1"]}`,
		`{"id":"p1","channel_id":"ch1","delete_at":1234,"file_ids":["f1"]}`,
	} {
		c := attachmentConnector(t, fetchPost(payload))
		_, err := c.ReadAttachment(context.Background(), core.AttachmentQuery{MessageRef: "mm:ch1:p1", FileID: "f1"})
		var ce *core.ConnectorError
		if !errors.As(err, &ce) || ce.Status != http.StatusNotFound {
			t.Fatalf("post %s: %v", payload, err)
		}
	}
}

func TestAttachmentHeaders(t *testing.T) {
	c := attachmentConnector(t, fetchPost(`{"id":"p1","channel_id":"ch1","file_ids":["f1"]}`), contracttest.Exchange{
		Method: http.MethodGet, URL: testBaseURL + "/api/v4/files/f1", Status: http.StatusOK, Text: "data",
		Header: map[string]string{"Content-Disposition": `attachment; filename="../note.txt"`, "Content-Type": "text/plain; charset=utf-8"},
	})
	content, err := c.ReadAttachment(context.Background(), core.AttachmentQuery{MessageRef: "mm:ch1:p1", FileID: "f1"})
	if err != nil || content.Name != "note.txt" || content.Type != "text/plain" || string(content.Content) != "data" {
		t.Fatalf("content=%+v err=%v", content, err)
	}
}

func TestAttachmentRefusalsBeforeDownload(t *testing.T) {
	ctx := context.Background()
	if _, err := attachmentConnector(t).ListAttachments(ctx, "mm:ch1"); err == nil {
		t.Fatal("channel without a post accepted")
	}
	if _, err := attachmentConnector(t).ReadAttachment(ctx, core.AttachmentQuery{ChannelType: core.ChannelTypeTeam, ChannelRef: "mm:ch2", MessageRef: "mm:ch1:p1", FileID: "f1"}); err == nil {
		t.Fatal("mismatched channel accepted")
	}
	c := attachmentConnector(t, fetchPost(filePost))
	content, err := c.ReadAttachment(ctx, core.AttachmentQuery{MessageRef: "mm:ch1:p1", FileID: "f1", MaxBytes: 3})
	if err == nil || len(content.Content) != 0 {
		t.Fatal("oversized file accepted")
	}
}

func TestAttachmentDownloadErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"over limit", http.StatusOK, "12345"},
		{"refused", http.StatusForbidden, testToken},
		{"gone", http.StatusNotFound, testToken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := attachmentConnector(t, fetchPost(`{"id":"p1","channel_id":"ch1","file_ids":["f1"]}`), contracttest.Exchange{
				Method: http.MethodGet, URL: testBaseURL + "/api/v4/files/f1", Status: tc.status, Text: tc.body,
			})
			content, err := c.ReadAttachment(context.Background(), core.AttachmentQuery{MessageRef: "mm:ch1:p1", FileID: "f1", MaxBytes: 4})
			var ce *core.ConnectorError
			if !errors.As(err, &ce) || ce.Status != tc.status || ce.Reason == "" || strings.Contains(err.Error(), testToken) || len(content.Content) != 0 {
				t.Fatalf("unexpected response: %v, %d bytes", err, len(content.Content))
			}
		})
	}
}
