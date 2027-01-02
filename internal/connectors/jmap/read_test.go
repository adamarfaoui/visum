package jmap

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/human-in-command/visum/internal/connectors/contracttest"
	"github.com/human-in-command/visum/internal/core"
)

func TestReadConversationWindow(t *testing.T) {
	const first = "2026-06-01T10:00:00Z"
	const middle = "2026-06-01T10:30:00Z"
	const last = "2026-06-01T11:00:00Z"
	const offset = "2026-06-01T12:00:00+02:00"
	const thread = "jmap:thread:T1"
	const single = "jmap:mail:M2"
	for _, tc := range []struct {
		query core.ChatQuery
		want  []string
	}{
		{core.ChatQuery{Ref: thread, Limit: 2}, []string{"jmap:M2", "jmap:M3"}},
		{core.ChatQuery{Ref: thread, After: first}, []string{"jmap:M2", "jmap:M3"}},
		{core.ChatQuery{Ref: thread, After: offset}, []string{"jmap:M2", "jmap:M3"}},
		{core.ChatQuery{Ref: thread, Until: middle, Limit: 1}, []string{"jmap:M2"}},
		{core.ChatQuery{Ref: single, After: offset, Until: middle}, []string{"jmap:M2"}},
		{core.ChatQuery{Ref: single, Until: first}, nil},
		{core.ChatQuery{Ref: single, After: middle}, nil},
	} {
		exchanges := []contracttest.Exchange{sessionExchange(), mailboxExchange(), identityExchange()}
		emails := []jmapEmail{sampleEmail("M2", "", "mb-inbox", middle, "Middle")}
		if tc.query.Ref == thread {
			exchanges = append(exchanges, jsonEx(http.MethodPost, testAPIURL, false, map[string]any{
				"methodResponses": [][]any{
					{"Thread/get", map[string]any{"list": []map[string]any{{"id": "T1", "emailIds": []string{"M1", "M2", "M3"}}}}, "th0"},
				},
			}))
			emails = []jmapEmail{
				sampleEmail("M3", "T1", "mb-inbox", last, "Last"),
				sampleEmail("M1", "T1", "mb-inbox", first, "First"),
				sampleEmail("M2", "T1", "mb-inbox", middle, "Middle"),
			}
		}
		tape := contracttest.NewTape(append(exchanges, getEmailsExchange("s1", emails))...)
		c, _ := openTestConnector(t, baseTestSettings(false), tape)
		messages, err := c.ReadConversation(context.Background(), tc.query)
		if err != nil {
			t.Fatal(err)
		}
		var refs []string
		for _, msg := range messages {
			refs = append(refs, msg.Ref)
		}
		if !slices.Equal(refs, tc.want) {
			t.Errorf("ReadConversation(%+v) = %v, want %v", tc.query, refs, tc.want)
		}
	}
}
