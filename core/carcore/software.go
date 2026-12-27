package carcore

import (
	"context"
	"encoding/json"
	"time"

	theia "github.com/perotheia/theia/go"
	ucmpb "github.com/perotheia/theia/go/msgs/system/services/ucm"
)

// The car's own software, which a person updates from her settings page (IVX-PLT-UPD v0.1, ivx-docs
// design/IVX-PLT/IVX_User_Triggered_Update_v0.1.md): the page's card asks her `/api/software`, and she asks Theia's UCM
// (UcmImageIf on UcmDaemon). She is its presenter and holds no privilege: UCM, State Management and the board's root
// helper judge every question, the ground station chose the release, and nothing she sends widens either. She reads
// nothing into a release; UCM's reason goes to the card as it is.

// The ledger's address of Theia's UCM (theia system/services/ucm), and how long its answer is waited for: an install
// may take State Management's own 1.5 s inside UCM.
const (
	ucmType = 0x8001000E
	ucmWait = 3 * time.Second
)

// imageAsker: what she asks UCM. An error: nobody answered.
type imageAsker interface {
	image(ctx context.Context) (*ucmpb.ImageStatus, error)
	check(ctx context.Context) (*ucmpb.UcmReply, error)
	install(ctx context.Context, release string) (*ucmpb.UcmReply, error)
}

type ucmAt struct{ ref *theia.Ref }

func (u ucmAt) image(ctx context.Context) (*ucmpb.ImageStatus, error) {
	return theia.Call[*ucmpb.ImageStatus](ctx, u.ref, &ucmpb.ImageRequest{})
}
func (u ucmAt) check(ctx context.Context) (*ucmpb.UcmReply, error) {
	return theia.Call[*ucmpb.UcmReply](ctx, u.ref, &ucmpb.CheckRequest{})
}
func (u ucmAt) install(ctx context.Context, release string) (*ucmpb.UcmReply, error) {
	return theia.Call[*ucmpb.UcmReply](ctx, u.ref, &ucmpb.InstallRequest{Release: release})
}

// askUCM: who is asked of the car's software: Theia's UCM, at the ledger's address, moved as every node of a second
// stack on one host is (theia.Peer). (A variable for her tests alone, as askCar is.)
var askUCM = func() imageAsker { return ucmAt{theia.Peer("ucm_daemon", theia.Addr{Type: ucmType})} }

// imageSteps: UCM's ImageStep as the card reads it.
var imageSteps = map[ucmpb.ImageStep]string{
	ucmpb.ImageStep_ImageStep_IMG_UNKNOWN: "unknown", ucmpb.ImageStep_ImageStep_IMG_CHECKING: "checking",
	ucmpb.ImageStep_ImageStep_IMG_UP_TO_DATE: "up_to_date", ucmpb.ImageStep_ImageStep_IMG_OFFERED: "offered",
	ucmpb.ImageStep_ImageStep_IMG_DOWNLOADING: "downloading", ucmpb.ImageStep_ImageStep_IMG_INSTALLING: "installing",
	ucmpb.ImageStep_ImageStep_IMG_DONE: "done", ucmpb.ImageStep_ImageStep_IMG_FAILED: "failed",
	ucmpb.ImageStep_ImageStep_IMG_NO_SERVER: "no_server",
}

// software answers the page's `/api/software`, {do: "state" | "check" | "install", release}, in her panel's form.
// parked: whether the car stands as she knows it (her car watch); known false: she has no word, and the card says
// nothing of it.
func software(ctx context.Context, ucm imageAsker, body []byte, parked func() (yes, known bool)) (uint32, []byte) {
	var asked struct {
		Do      string `json:"do"`
		Release string `json:"release"`
	}
	if json.Unmarshal(body, &asked) != nil {
		return refusal(400, "the question is no JSON")
	}
	ctx, cancel := context.WithTimeout(ctx, ucmWait)
	defer cancel()
	var out any
	switch asked.Do {
	case "state":
		s, err := ucm.image(ctx)
		if err != nil {
			return refusal(503, "the update service does not answer")
		}
		step, ok := imageSteps[s.GetStep()]
		if !ok {
			step = "unknown"
		}
		state := map[string]any{"valid": s.GetValid() != 0, "runs": s.GetRuns(), "offered": s.GetOffered(), "step": step,
			"reason": s.GetReason(), "checked_at": s.GetCheckedAt(), "at": s.GetAt()}
		if yes, known := parked(); known {
			state["parked"] = yes
		}
		out = state
	case "check", "install":
		var r *ucmpb.UcmReply
		var err error
		if asked.Do == "check" {
			r, err = ucm.check(ctx)
		} else {
			r, err = ucm.install(ctx, asked.Release)
		}
		if err != nil {
			return refusal(503, "the update service does not answer")
		}
		out = map[string]any{"accepted": r.GetAccepted() != 0, "reason": r.GetReason()}
	default:
		return refusal(400, "state, check or install")
	}
	b, err := json.Marshal(out)
	if err != nil {
		return refusal(500, err.Error())
	}
	return 200, b
}
