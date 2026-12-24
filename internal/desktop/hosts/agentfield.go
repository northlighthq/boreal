package hosts

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/sshx"
)

const (
	anyAgentKey    = "Any key in the agent"
	fingerprintLen = 16
)

type agentField struct {
	path    widget.Editor
	refresh widget.Clickable
	key     kit.Select
	keys    []string
	opts    []kit.Option
	status  string
	failed  bool
	remote  bool
}

func (field *agentField) load(selected string) {
	path := strings.TrimSpace(field.path.Text())
	info, err := sshx.InspectAgent(path)
	field.remote = !sshx.LocalAgentPath(path)
	field.failed = err != nil
	field.status = agentStatus(info, err)
	field.keys = []string{""}
	field.opts = []kit.Option{{Label: anyAgentKey}}

	for _, agentKey := range info.Keys {
		field.keys = append(field.keys, agentKey.Fingerprint)
		field.opts = append(field.opts, kit.Option{Label: agentKeyLabel(agentKey), Icon: icons.Key})
	}

	if selected != "" && !slices.Contains(field.keys, selected) {
		field.keys = append(field.keys, selected)
		field.opts = append(field.opts, kit.Option{Label: shortFingerprint(selected) + "  ·  not in the agent now", Icon: icons.Key})
	}

	field.key.Value = max(slices.Index(field.keys, selected), 0)
}

func (field *agentField) chosen() string {
	if field.key.Value < 0 || field.key.Value >= len(field.keys) {
		return ""
	}

	return field.keys[field.key.Value]
}

func agentStatus(info sshx.AgentInfo, err error) string {
	switch {
	case errors.Is(err, sshx.ErrAgentOff):
		return "The agent is off for this host."
	case errors.Is(err, sshx.ErrRemoteAgent):
		return "Only an agent on this computer can be used."
	case err != nil && info.Path != "":
		return "Found " + sshx.AgentName(info.Path) + ", but it didn't list its keys. It may be locked."
	case err != nil:
		return "No agent found."
	case len(info.Keys) == 1:
		return "Found " + sshx.AgentName(info.Path) + " with 1 key."
	}

	return "Found " + sshx.AgentName(info.Path) + " with " + strconv.Itoa(len(info.Keys)) + " keys."
}

func agentKeyLabel(agentKey sshx.AgentKey) string {
	name := agentKey.Comment

	if name == "" {
		name = "Unnamed key"
	}

	return name + "  ·  " + strings.ToUpper(strings.TrimPrefix(agentKey.Type, "ssh-")) + "  ·  " + shortFingerprint(agentKey.Fingerprint)
}

func shortFingerprint(fp string) string {
	fp = strings.TrimPrefix(fp, "SHA256:")

	if len(fp) > fingerprintLen {
		fp = fp[:fingerprintLen] + "…"
	}

	return fp
}

func (editor *Editor) agentRows(field func(string, layout.Widget) layout.FlexChild) []layout.FlexChild {
	ui := editor.app.Kit()
	th := ui.Th
	agent := &editor.agent

	return []layout.FlexChild{
		field("Agent", func(gtx Context) Dimensions {
			if agent.refresh.Clicked(gtx) {
				agent.load(agent.chosen())
			}

			color := th.TextMuted

			if agent.failed {
				color = th.Danger
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Field(gtx, &agent.path, kit.FieldOpts{
						Hint:    "Automatic",
						Mono:    true,
						Invalid: agent.remote,
						Trailing: func(gtx Context) Dimensions {
							return ui.IconButtonSized(gtx, &agent.refresh, icons.Refresh, false, 22, 16, th.TextMuted)
						},
					})
				}),
				layout.Rigid(kit.Gap(6)),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: color, MaxLines: 2}, agent.status)
				}),
				layout.Rigid(kit.Gap(4)),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3}, agentHint)
				}),
			)
		}),
		field("Key", func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return ui.SelectOptions(gtx, &agent.key, agent.opts) }),
				layout.Rigid(kit.Gap(4)),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3}, "With many keys in the agent, pick the one for this host. Servers usually stop after 6 tries.")
				}),
			)
		}),
	}
}
