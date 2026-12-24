package ui

import "gioui.org/io/semantic"

func Named(gtx Context, name string) {
	semantic.Button.Add(gtx.Ops)

	if name != "" {
		semantic.DescriptionOp(name).Add(gtx.Ops)
	}
}

func Choice(gtx Context, name string, selected bool) {
	Named(gtx, name)
	semantic.RadioButton.Add(gtx.Ops)
	semantic.SelectedOp(selected).Add(gtx.Ops)
}
