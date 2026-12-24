package core

import (
	"testing"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

func TestTrackDefaults(t *testing.T) {
	st := protocol.Station{
		Repositories: []string{"/assigned"},
		Agent:        protocol.Agent{Engine: "cursor", Model: "preferred"},
	}
	for _, tc := range []struct {
		req   protocol.Request
		agent protocol.Agent
		dir   string
	}{
		{protocol.Request{Repository: "/assigned"}, st.Agent, "/assigned"},
		{protocol.Request{Dir: "/other", Engine: "cursor"}, st.Agent, "/other"},
		{protocol.Request{Dir: "/other", Engine: "claude"}, protocol.Agent{Engine: "claude"}, "/other"},
		{protocol.Request{Dir: "/other", Model: "alternative"}, protocol.Agent{Engine: "cursor", Model: "alternative"}, "/other"},
	} {
		got, dir, err := resolveTrack(st, tc.req)
		if err != nil || got != tc.agent || dir != tc.dir {
			t.Errorf("resolve %+v: %+v %q %v", tc.req, got, dir, err)
		}
	}
	for _, req := range []protocol.Request{
		{Repository: "/other"},
		{Repository: "/assigned", Dir: "/assigned"},
		{Dir: "/other", Model: "two words"},
		{Dir: "/other", Engine: "other"},
	} {
		if _, _, err := resolveTrack(st, req); err == nil {
			t.Errorf("accepted %+v", req)
		}
	}
}
