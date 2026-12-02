package daemon

import (
	"cmp"
	"context"

	"github.com/bluegardenproject/tracks/internal/rpc"
	"github.com/bluegardenproject/tracks/internal/side"
	"github.com/bluegardenproject/tracks/internal/track"
	"github.com/bluegardenproject/tracks/internal/tracks"
)

// sideNew is create for a side track alone, which create takes too.
func (c Config) sideNew(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.CreateParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	if !p.Side {
		return nil, tracks.Problem("side-new makes side tracks only.")
	}
	return c.create(ctx, call)
}

func (c Config) sideList(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.TrainListParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	sides, err := c.Tracks.SideTracks(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	out := rpc.SideListResult{Sides: []rpc.SideTrack{}}
	if mainID, name, ok, err := c.Tracks.MainOf(ctx, p.ID); err != nil {
		return nil, err
	} else if ok && mainID != "" {
		out.Main = &rpc.SideTrack{ID: mainID, Name: name}
	}
	asked, err := c.Tracks.Unanswered(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	for _, t := range sides {
		status, pr := t.Status(), track.PRStatus(t.PRs)
		st := rpc.SideTrack{ID: t.ID, Name: t.Name, Title: t.Title, Handle: t.Side, Status: status.Label, PR: pr.Label,
			StatusID: status.ID, PRID: pr.ID, Ended: !t.Open(), Waits: side.Asked(asked, t.Side)}
		for _, pr := range t.PRs {
			if !pr.Attached() {
				st.PRs = append(st.PRs, pr.URL)
			}
		}
		out.Sides = append(out.Sides, st)
	}
	return out, nil
}

func (c Config) sideEnd(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.SideEndParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	st, err := c.Tracks.EndSide(ctx, p.ID, p.Handle)
	if err != nil {
		return nil, err
	}
	return rpc.SideEndResult{Name: cmp.Or(st.Title, st.Name), Handle: st.Side}, nil
}

func (c Config) sideRestart(ctx context.Context, call *rpc.Call) (any, error) {
	var p rpc.SideRestartParams
	if err := call.Decode(&p); err != nil {
		return nil, err
	}
	st, err := c.Tracks.RestartSide(ctx, p.ID, p.Handle, call.Progress)
	if err != nil {
		c.Log.Printf("restarting side track %s of %s failed: %v", p.Handle, p.ID, err)
		return nil, err
	}
	c.Log.Printf("restarted side track %s's agent", st.Name)
	return rpc.SideRestartResult{Name: cmp.Or(st.Title, st.Name), Handle: st.Side}, nil
}

func (c Config) sideModels(context.Context, *rpc.Call) (any, error) {
	def, allowed, err := c.Tracks.SideModels()
	if err != nil {
		return nil, err
	}
	return rpc.SideModelsResult{Default: def, Allowed: allowed}, nil
}
